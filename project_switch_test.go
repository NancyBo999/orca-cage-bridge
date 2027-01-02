package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func projectTeam(dir string) *team {
	return &team{id: selfID, dir: dir, call: func(_ context.Context, _ string, args ...string) (json.RawMessage, error) {
		switch args[0] + " " + args[1] {
		case "agent show":
			return json.Marshal(map[string]any{"places": []any{map[string]any{"kind": "chat", "agent": "claude", "hostId": "local", "worktreeId": "source", "orcaSessionId": selfID}}})
		case "worktree show":
			return json.Marshal(map[string]any{"worktree": map[string]any{"id": "source", "hostId": "local", "path": dir, "address": map[string]string{"worktree": "id:source", "environment": "local"}}})
		default:
			return nil, fmt.Errorf("unexpected request")
		}
	}}
}

// An external CLI fixture acknowledges controls, records only what the bridge
// actually delivered, and completes each user turn through a real OS pipe.
const projectGuest = `#!/usr/bin/python3
import json, os, sys
home=os.environ["HOME"]
args=sys.argv[1:]
def save(kind,**kw):
    with open(home+"/events","a") as f:f.write(json.dumps(dict(kind=kind,cwd=os.getcwd(),**kw))+"\n")
def send(**m):
    print(json.dumps(m),flush=True)
save("start",args=args)
for line in sys.stdin:
    m=json.loads(line)
    if m["type"]=="control_request":
        req=m["request"]
        save(req["subtype"],req=req)
        if os.path.exists(home+"/fail-init") and req["subtype"]=="initialize":
            send(type="control_response",response=dict(subtype="error",request_id=m["request_id"],error="PRIVATE"))
        else:
            send(type="control_response",response=dict(subtype="success",request_id=m["request_id"],response={}))
    if m["type"]=="user":
        save("user",msg=m["message"])
        send(type="result",session_id=m.get("session_id"),subtype="success",num_turns=1,result="OK")
`

type pickerRun struct {
	in   *io.PipeWriter
	out  *bufio.Reader
	done chan int
	diag *bytes.Buffer
	stop context.CancelFunc
}

func openPickerChat(t *testing.T, s sandbox, dir string, choose projectChooser, options []string) *pickerRun {
	return openPickerWithTeam(t, s, dir, choose, options, projectTeam(dir), projectGuest)
}

func openPickerWithTeam(t *testing.T, s sandbox, dir string, choose projectChooser, options []string, link *team, guest string) *pickerRun {
	t.Helper()
	writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", `    shift; exec "$HOME/chat" "$@";;`, 1))
	writeFile(t, s.home+"/chat", guest)
	src, in := io.Pipe()
	out, dst := io.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	r := &pickerRun{in, bufio.NewReader(out), make(chan int, 1), &bytes.Buffer{}, cancel}
	b := bridge{home: s.home, dir: dir, in: src, out: dst, diagnostic: r.diag, timeout: 2 * time.Second, poll: time.Second, team: link, choose: choose}
	go func() { code := b.run(ctx, options); r.done <- code; dst.Close(); src.Close() }()
	t.Cleanup(func() { cancel(); in.Close(); out.Close() })
	return r
}

func (r *pickerRun) send(t *testing.T, line string) fields {
	t.Helper()
	if _, err := io.WriteString(r.in, strings.TrimSpace(line)+"\n"); err != nil {
		t.Fatal(err)
	}
	for {
		raw, err := r.out.ReadBytes('\n')
		if err != nil {
			t.Fatalf("unexpected EOF: %v", err)
		}
		var f fields
		if json.Unmarshal(raw, &f) != nil {
			t.Fatalf("invalid row %s", raw)
		}
		switch f.text("type") {
		case "control_response":
			if !strings.Contains(line, "control_request") {
				t.Fatalf("internal control leaked %s", raw)
			}
			return f
		case "result":
			if strings.Contains(line, `"subtype":"interrupt"`) {
				continue
			} // cancelled turn may finish first
			return f
		}
	}
}
func (r *pickerRun) finish(t *testing.T) {
	t.Helper()
	r.in.Close()
	if code := <-r.done; code != 0 {
		t.Fatal(code, r.diag.String())
	}
	r.stop()
}

const initFixture = `{"type":"control_request","request_id":"open","request":{"subtype":"initialize","hooks":{"private-hook":[]},"sdkMcpServers":["unsafe"],"appendSystemPrompt":"Keep this guidance."}}`

type captured struct {
	Kind, Cwd string
	Args      []string
	Msg, Req  fields
}

func deliveries(t *testing.T, s sandbox) (starts, users, controls []captured) {
	t.Helper()
	log, err := os.ReadFile(s.home + "/events")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range bytes.Split(bytes.TrimSpace(log), []byte("\n")) {
		var e captured
		if json.Unmarshal(row, &e) != nil {
			t.Fatal(string(row))
		}
		switch e.Kind {
		case "start":
			starts = append(starts, e)
		case "user":
			users = append(users, e)
		default:
			controls = append(controls, e)
		}
	}
	return
}
func argValue(args []string, key string) string {
	if i := slices.Index(args, key); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return "<absent>"
}

func addShare(t *testing.T, s sandbox, name string) string {
	t.Helper()
	p := filepath.Join(s.home, name)
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.home + "/ready")
	var v struct{ Data map[string]json.RawMessage }
	_ = json.Unmarshal(raw, &v)
	for _, item := range []struct {
		key   string
		extra any
	}{{"projects", p}, {"project_groups", map[string]any{"workspace": p, "folders": []string{p}}}} {
		old := v.Data[item.key]
		add, _ := json.Marshal(item.extra)
		fresh := string(old[:len(old)-1]) + "," + string(add) + "]"
		raw = bytes.Replace(raw, old, []byte(fresh), 1)
	}
	writeFile(t, s.home+"/ready", string(raw))
	return p
}

func TestSwitchKeepsSessionAndRestoresOnlyAllowedControls(t *testing.T) {
	s := newSandbox(t)
	target := addShare(t, s, "第二个目录")
	choose := func(_ context.Context, d projectDialog) int { return slices.Index(d.Paths, target) }
	r := openPickerChat(t, s, s.home, choose, native)
	r.send(t, initFixture)
	r.send(t, `{"type":"control_request","request_id":"model","request":{"subtype":"set_model","model":"example-high"}}`)
	r.send(t, `{"type":"control_request","request_id":"perm","request":{"subtype":"set_permission_mode","mode":"bypassPermissions"}}`)
	r.send(t, `{"type":"control_request","request_id":"prefs","request":{"subtype":"apply_flag_settings","settings":{"effortLevel":"high"}}}`)
	r.send(t, `{"type":"control_request","request_id":"unsafe","request":{"subtype":"apply_flag_settings","settings":{"permissions":{"additionalDirectories":["/private-attachment"],"allow":["Read"]}}}}`)
	r.send(t, projectInput("prior context"))
	if resp := r.send(t, projectInput("选项目")); !strings.Contains(resp.text("result"), target) {
		t.Fatalf("no selection: %s", resp.text("result"))
	}
	r.send(t, projectInput("edit exactly one file"))
	if resp := r.send(t, projectInput("退出项目")); !strings.Contains(resp.text("result"), "纯聊天") {
		t.Fatal("failed to detach")
	}
	r.send(t, projectInput("after detach"))
	r.finish(t)
	starts, users, controls := deliveries(t, s)
	if len(starts) != 3 || len(users) != 3 || users[0].Cwd != s.dir || users[1].Cwd != target || users[2].Cwd != s.dir {
		t.Fatalf("wrong directories or #turns %+v / %+v", starts, users)
	}
	for i, g := range starts {
		if i > 0 && (argValue(g.Args, "--resume") != progressSID || slices.Contains(g.Args, "--session-id") || argValue(g.Args, "--system-prompt-snapshot") != "off") {
			t.Errorf("bad resume: %v", g.Args)
		}
		if !slices.Contains(g.Args, "--restricted") || argValue(g.Args, "--setting-sources") != "" || !slices.Contains(g.Args, "--strict-mcp-config") || argValue(g.Args, "--permission-mode") != "default" {
			t.Error("unsafe launch", g.Args)
		}
		tools := strings.Split(argValue(g.Args, "--tools"), ",")
		if i == 1 {
			slices.Sort(tools)
			if strings.Join(tools, ",") != "Edit,Glob,Grep,Read,Write" {
				t.Error("wrong tool scope", tools)
			}
		} else if len(tools) != 1 || tools[0] != "" {
			t.Error("kept file tools after detach")
		}
	}
	seen := map[string]bool{}
	for _, e := range controls {
		if e.Cwd != target {
			continue
		}
		raw, _ := json.Marshal(e.Req)
		if strings.Contains(string(raw), "unsafe") || strings.Contains(string(raw), "private-hook") || strings.Contains(string(raw), "private-attachment") || strings.Contains(string(raw), "bypassPermissions") || strings.Contains(string(raw), noFilesPrompt) {
			t.Fatal("stale system prompt, permission or attachment leaked", string(raw))
		}
		switch e.Kind {
		case "initialize":
			seen[e.Kind] = strings.Contains(e.Req.text("appendSystemPrompt"), "Keep this guidance.") && strings.Contains(e.Req.text("appendSystemPrompt"), target)
			if string(e.Req["sdkMcpServers"]) != `["orca_team"]` || !strings.Contains(e.Req.text("appendSystemPrompt"), "mcp__orca_team__consult") {
				t.Error("selecting a project lost Claude's consultation tool")
			}
		case "set_model":
			seen[e.Kind] = e.Req.text("model") == "example-high"
		case "set_permission_mode":
			seen[e.Kind] = e.Req.text("mode") == "default"
		case "apply_flag_settings":
			seen[e.Kind] = strings.Contains(string(raw), "high")
		}
	}
	for _, k := range []string{"initialize", "set_model", "set_permission_mode", "apply_flag_settings"} {
		if !seen[k] {
			t.Error("missing control", k)
		}
	}
}

func TestChosenFirstTurnUsesOriginalHistoryAndNeverReplaysAQuestion(t *testing.T) {
	for _, combined := range []bool{true, false} {
		t.Run(fmt.Sprint(combined), func(t *testing.T) {
			s := newSandbox(t)
			target := addShare(t, s, "other")
			r := openPickerChat(t, s, s.home, func(_ context.Context, d projectDialog) int { return slices.Index(d.Paths, target) }, native)
			r.send(t, initFixture)
			body := handoffStart + " …]\n[user] DEMO_HISTORY\n" + handoffEnd + "\n\n选项目"
			if combined {
				body += "\nfix now"
			}
			r.send(t, projectInput(body))
			if !combined {
				r.send(t, projectInput("当前项目"))
				r.send(t, projectInput("fix now"))
			}
			r.send(t, projectInput("next"))
			r.finish(t)
			starts, users, _ := deliveries(t, s)
			if len(users) != 2 || len(starts) != 2 || users[0].Cwd != target || argValue(starts[1].Args, "--session-id") != progressSID || slices.Contains(starts[1].Args, "--resume") {
				t.Fatalf("wrong #turns or fake resume: %#v", users)
			}
			first, second := string(users[0].Msg["content"]), string(users[1].Msg["content"])
			if !strings.Contains(first, "DEMO_HISTORY") || !strings.Contains(first, "fix now") || strings.Contains(first, "选项目") || strings.Contains(second, "DEMO_HISTORY") || !strings.Contains(second, "next") {
				t.Fatalf("context dropped or replayed: %s %s", first, second)
			}
		})
	}
}
