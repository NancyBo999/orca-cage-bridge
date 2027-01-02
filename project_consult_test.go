package main

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Drive a real project rotation over stdio. The simulated client checks
// discovery, native tool approval and MCP execution as separate steps.
const projectConsultGuest = `
        def rpc(method, params):
            msg=dict(id=1,jsonrpc="2.0",method=method,params=params)
            send(type="control_request",request_id="mcp",request=dict(subtype="mcp_message",server_name="orca_team",message=msg))
            result=json.loads(sys.stdin.readline())["response"]
            return result.get("response",{}).get("mcp_response",{}).get("result",{})
        agent=m["message"]["content"]
        if isinstance(agent,list): agent=agent[0]["text"]
        defs=rpc("tools/list",{}).get("tools",[])
        args=dict(agent=agent,task="Review demo.txt")
        if [d["name"] for d in defs]!=["consult"]:
            outcome="wrong catalog"
        elif agent not in defs[0]["inputSchema"]["properties"]["agent"]["enum"]:
            outcome="missing agent"
        else:
            send(type="control_request",request_id="permission",request=dict(subtype="can_use_tool",tool_name="mcp__orca_team__consult",input=args))
            answer=json.loads(sys.stdin.readline())["response"]["response"]
            if answer["behavior"]!="allow":
                outcome="blocked"
            else:
                r=rpc("tools/call",dict(name="consult",arguments=args))
                outcome=r["content"][0]["text"]
        send(type="result",session_id=m["session_id"],subtype="success",num_turns=1,result=outcome)
`

func TestSelectedChatConsultsOnlyMatchingProject(t *testing.T) {
	for _, alias := range []string{"codex", "antigravity", "gemini", "反重力"} {
		t.Run(alias, func(t *testing.T) {
			s := newSandbox(t)
			picked := addShare(t, s, "selected 项目")
			link := projectTeam(s.home)
			normal := link.call
			agent := "antigravity"
			if alias == "codex" {
				agent = "codex"
			}
			approvals, launches, sends, reads := 0, 0, 0, 0
			approved := ""
			link.confirm = func(_ context.Context, a approval) decision {
				approvals++
				approved = a.Task
				if !a.Selected || a.Incoming || a.Directory != picked || !strings.HasSuffix(a.Task, "\nReview demo.txt") || !strings.Contains(a.Task, picked) || !strings.Contains(strings.ToLower(a.Target), agent) {
					t.Error("review displayed the wrong destination, agent or task")
					return cancelTask
				}
				return permitOnce
			}
			link.call = func(ctx context.Context, input string, args ...string) (json.RawMessage, error) {
				switch strings.Join(args[:2], " ") {
				case "worktree show":
					if slices.Contains(args, "path:"+picked) || slices.Contains(args, "id:chosen") {
						return json.Marshal(map[string]any{"worktree": map[string]any{"hostId": "local", "path": picked, "id": "chosen", "address": map[string]string{"environment": "local", "worktree": "id:chosen"}}})
					}
				case "agent show":
					if slices.Contains(args, "orca_session_id:"+childID) {
						// Orca 1.4.329 has no places until the first user turn.
						if sends == 0 {
							return json.RawMessage(`{"kind":"chat","places":[]}`), nil
						}
						return json.Marshal(map[string]any{"places": []any{map[string]string{"agent": agent, "kind": "chat", "hostId": "local", "orcaSessionId": childID, "worktreeId": "chosen"}}})
					}
				case "agent models":
					if agent != "antigravity" || !slices.Contains(args, "id:chosen") {
						t.Error("models from wrong directory")
					}
					return json.RawMessage(`{"models":[{"id":"claude-other","isDefault":true},{"id":"gemini-demo"}]}`), nil
				case "agent launch":
					launches++
					if approvals != 1 || !slices.Contains(args, "id:chosen") || !slices.Contains(args, agent) || slices.Contains(args, "--prompt") || (agent == "antigravity" && !slices.Contains(args, "gemini-demo")) {
						t.Error("launched an unapproved target")
					}
					return json.RawMessage(`{"worktreeId":"chosen","outcome":{"kind":"structured","sessionId":"` + childID + `"}}`), nil
				case "agent read":
					reads++
					var entries = []any{}
					if reads > 1 {
						entries = []any{map[string]string{"kind": "message", "role": "user", "text": approved}, map[string]string{"kind": "message", "role": "assistant", "text": "REVIEW_OK"}}
					}
					return json.Marshal(map[string]any{"agent": agent, "kind": "chat", "source": "chat", "state": "done", "limited": false, "orcaSessionId": childID, "entries": entries})
				case "agent send":
					sends++
					if launches != 1 || reads != 1 || !slices.Equal(args, []string{"agent", "send", "orca_session_id:" + childID, "--text", approved}) {
						t.Error("unconfirmed or modified delivery")
					}
					return json.RawMessage(`{"receipt":{"kind":"chat","orcaSessionId":"` + childID + `","requestId":"` + reqID + `"}}`), nil
				case "agent wait":
					return json.RawMessage(`{"status":"done","outcome":"success"}`), nil
				}
				return normal(ctx, input, args...)
			}
			guest := projectGuest[:strings.Index(projectGuest, `        send(type="result"`)] + projectConsultGuest
			r := openPickerWithTeam(t, s, s.home, func(_ context.Context, d projectDialog) int { return slices.Index(d.Paths, picked) }, native, link, guest)
			r.send(t, initFixture)
			for _, command := range []string{"选项目", "当前项目"} {
				receipt := r.send(t, projectInput(command))
				status := receipt.text("result")
				if !strings.Contains(status, picked) || !strings.Contains(status, "Codex") ||
					!strings.Contains(status, "反重力") || !strings.Contains(status, version) ||
					string(receipt["num_turns"]) != "0" {
					t.Errorf("missing local collaboration status: %s", status)
				}
			}
			_, err := r.in.Write([]byte(projectInput(alias)))
			if err != nil {
				t.Fatal(err)
			}
			read := func() fields {
				line, err := r.out.ReadBytes('\n')
				var f fields
				if err != nil || json.Unmarshal(line, &f) != nil {
					t.Fatalf("lost SDK frame: %v", err)
				}
				return f
			}
			req := read()
			if req.text("request_id") != "permission" || !bytes.Contains(req["request"], []byte("mcp__orca_team__consult")) {
				t.Fatalf("native permission never arrived: %s", req.text("result"))
			}
			if _, err := r.in.Write([]byte(`{"type":"control_response","response":{"subtype":"success","request_id":"permission","response":{"behavior":"allow"}}}` + "\n")); err != nil {
				t.Fatal(err)
			}
			result := read()
			r.finish(t)
			if got := result.text("result"); got != "REVIEW_OK" || approvals != 1 || launches != 1 || sends != 1 {
				t.Fatalf("wrong approval, delivery or return path: %s, %d/%d/%d", got, approvals, launches, sends)
			}
		})
	}
}

func TestSelectedChatExplainsMissingOrcaWorkspaceWithoutStartingModel(t *testing.T) {
	s := newSandbox(t)
	r := openPickerChat(t, s, s.home, func(context.Context, projectDialog) int { return 0 }, native)
	r.send(t, initFixture)
	for _, command := range []string{"选项目", "当前项目"} {
		receipt := r.send(t, projectInput(command))
		message := receipt.text("result")
		if !strings.Contains(message, s.dir) || !strings.Contains(message, "在 Orca") || !strings.Contains(message, "协作") ||
			strings.Contains(message, "已匹配") || string(receipt["num_turns"]) != "0" {
			t.Errorf("misleading collaboration availability: %s", message)
		}
	}
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if len(users) != 0 {
		t.Fatal("status should be local")
	}
}

func TestSelectedDestinationCannotPointBackToAnUnrelatedChat(t *testing.T) {
	for _, tc := range []struct{ name, id, host, environment, selector string }{
		{"different-path-same-id", "source", "local", "local", "id:source"},
		{"wrong-host", "picked", "remote", "local", "id:picked"},
		{"wrong-address", "picked", "local", "local", "id:source"},
		{"wrong-environment", "picked", "local", "remote", "id:picked"},
		{"empty-id", "", "local", "local", "id:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSandbox(t)
			link := projectTeam(s.home)
			normal := link.call
			link.call = func(ctx context.Context, input string, args ...string) (json.RawMessage, error) {
				if slices.Contains(args, "path:"+s.dir) {
					return json.Marshal(map[string]any{"worktree": map[string]any{"path": s.dir, "id": tc.id, "hostId": tc.host, "address": map[string]string{"environment": tc.environment, "worktree": tc.selector}}})
				}
				return normal(ctx, input, args...)
			}
			r := openPickerWithTeam(t, s, s.home, func(context.Context, projectDialog) int { return 0 }, native, link, projectGuest)
			r.send(t, initFixture)
			text := r.send(t, projectInput("选项目")).text("result")
			r.finish(t)
			if !strings.Contains(text, "已选项目") || !strings.Contains(text, "在 Orca") || strings.Contains(text, "已匹配") {
				t.Fatal("wrong local project treated as a valid destination")
			}
		})
	}
}

// Refusal at any boundary must leave the original workspace untouched.
// After a confirmed delivery the remote task may finish, but its text
// must not be returned to a chat with a stale project binding.
func TestSelectedConsultRevalidatesBeforeEachSideEffect(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		reviews, launches, sends int
	}{
		{"not-registered", 0, 0, 0}, {"decline", 1, 0, 0}, {"stop", 1, 0, 0},
		{"workspace-replaced", 1, 0, 0}, {"address-changed", 1, 0, 0}, {"share-revoked", 1, 0, 0},
		{"changed-on-launch", 1, 1, 0}, {"wrong-launch", 1, 1, 0},
		{"moved-during-turn", 1, 1, 1}, {"wrong-child", 1, 1, 1}, {"empty-place", 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			target := destination{"chosen", "identity:wt2:local:" + reqID, "/chosen"}
			c := &team{id: selfID, dir: "/original"}
			reviews, launches, sends := 0, 0, 0
			w := sessionWire{ctx: ctx, team: c, selected: true, dir: target.dir}
			w.selectedTarget = func(context.Context) (destination, error) {
				d := target
				switch {
				case tc.name == "not-registered":
					return destination{}, errProjectTarget
				case tc.name == "share-revoked" && reviews > 0:
					return destination{}, errPickChanged
				case tc.name == "workspace-replaced" && reviews > 0:
					d.id = "replacement"
				case tc.name == "address-changed" && reviews > 0:
					d.selector = "id:chosen"
				case tc.name == "changed-on-launch" && launches > 0:
					d.dir = "/other"
				case tc.name == "moved-during-turn" && sends > 0:
					d.dir = "/other"
				}
				return d, nil
			}
			c.confirm = func(_ context.Context, a approval) decision {
				reviews++
				if !a.Selected || a.Directory != "/chosen" || !strings.HasSuffix(a.Task, "\nReview") || !strings.Contains(a.Task, "/chosen") || strings.Contains(a.Task, "/original") {
					t.Fatal("wrong scope")
				}
				if tc.name == "decline" {
					return cancelTask
				}
				if tc.name == "stop" {
					cancel()
				}
				return permitOnce
			}
			c.call = func(_ context.Context, _ string, args ...string) (json.RawMessage, error) {
				switch strings.Join(args[:2], " ") {
				case "agent launch":
					launches++
					if !slices.Contains(args, target.selector) || slices.Contains(args, "--prompt") {
						t.Fatal("wrong or nonempty launch")
					}
					id := "chosen"
					if tc.name == "wrong-launch" {
						id = "original"
					}
					return json.RawMessage(`{"worktreeId":"` + id + `","outcome":{"kind":"structured","sessionId":"` + childID + `"}}`), nil
				case "agent read":
					if sends > 0 {
						t.Fatal("read answer after the project or target changed")
					}
					return json.RawMessage(`{"agent":"codex","kind":"chat","source":"chat","limited":false,"entries":[],"orcaSessionId":"` + childID + `"}`), nil
				case "agent send":
					sends++
					return json.RawMessage(`{"receipt":{"kind":"chat","requestId":"` + reqID + `","orcaSessionId":"` + childID + `"}}`), nil
				case "agent wait":
					return json.RawMessage(`{"status":"done","outcome":"success"}`), nil
				case "agent show":
					if tc.name == "empty-place" {
						return json.RawMessage(`{"places":[]}`), nil
					}
					return json.RawMessage(`{"places":[{"kind":"chat","agent":"codex","hostId":"local","worktreeId":"old","orcaSessionId":"` + childID + `"}]}`), nil
				default:
					t.Fatalf("unexpected command %v", args)
				}
				return nil, errHost
			}
			got, err := w.callTool(ctx, json.RawMessage(`{"name":"consult","arguments":{"agent":"codex","task":"Review"}}`))
			if err == nil || got != "" || reviews != tc.reviews || launches != tc.launches || sends != tc.sends {
				t.Fatalf("unexpected result: %q, %v, %d/%d/%d", got, err, reviews, launches, sends)
			}
			if sends > 0 && err != errTurn {
				t.Error("sent task cannot be reported as unsent")
			}
		})
	}
}

func TestSelectedConsultNeverExposesOtherToolsOrPaths(t *testing.T) {
	var guest, sdk bytes.Buffer
	c := &team{id: selfID, dir: "/old"}
	w := sessionWire{ctx: context.Background(), team: c, selected: true, dir: "/chosen", guest: &frameWriter{dst: &guest}, sdk: &frameWriter{dst: &sdk}}
	w.selectedTarget = func(context.Context) (destination, error) {
		t.Error("invalid tool reached project lookup")
		return destination{}, errHost
	}
	for _, tc := range []struct{ tool, input string }{
		{"mcp__orca_team__report", `{"outcome":"succeeded","summary":"fake"}`},
		{"mcp__another__consult", `{"agent":"codex","task":"Review"}`},
		{"mcp__orca_team__consult", `{"agent":"codex","task":"Review","cwd":"/old"}`},
		{"mcp__orca_team__consult", `{"agent":"other","task":"Review"}`},
		{"mcp__orca_team__consult", `{"agent":"codex","task":"hidden\u202e"}`},
		{"Bash", `{"command":"id"}`},
		{"Write", `{"file_path":"/old/item"}`},
	} {
		guest.Reset()
		sdk.Reset()
		raw := []byte(`{"type":"control_request","request_id":"p","request":{"subtype":"can_use_tool","tool_name":"` + tc.tool + `","input":` + tc.input + `}}`)
		if err := w.receive(raw); err != nil || sdk.Len() != 0 || !strings.Contains(guest.String(), `"behavior":"deny"`) {
			t.Fatalf("unexpected permission forwarded: %s (%v)", tc.tool, err)
		}
	}
	for _, args := range []string{
		`{"name":"report","arguments":{"outcome":"succeeded","summary":"fake"}}`,
		`{"name":"consult","arguments":{"agent":"codex","task":"Review","cwd":"/old"}}`,
		`{"name":"consult","arguments":{"agent":"remote","task":"Review"}}`,
		`{"name":"consult","arguments":{"agent":"antigravity","task":"bad\u0000"}}`,
	} {
		guest.Reset()
		sdk.Reset()
		if err := w.receive(rpcFrame("direct", "orca_team", "tools/call", args)); err != nil {
			t.Fatal(err)
		}
		w.wait()
		if sdk.Len() != 0 || !strings.Contains(guest.String(), `"isError":true`) {
			t.Fatal("direct MCP call bypassed the selected-project policy")
		}
	}
}
