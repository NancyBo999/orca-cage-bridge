package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func projectInput(text string) string {
	m, _ := json.Marshal(map[string]any{
		"type": "user", "session_id": progressSID, "uuid": reqID, "parent_tool_use_id": nil,
		"message": map[string]any{"role": "user", "content": []map[string]string{{"type": "text", "text": text}}},
	})
	return string(m) + "\n"
}

// An exactly matching user command in a native chat must stay on this Mac.
// A regular message mentioning it must still reach the guest unmodified.
func TestCurrentProjectIsLocalAndCostsNoModelTurn(t *testing.T) {
	for _, scope := range []string{"shared", "limited"} {
		t.Run(scope, func(t *testing.T) {
			s := newSandbox(t)
			dir, want := s.dir, "project with spaces"
			if scope == "limited" {
				dir, want = s.home, "纯聊天"
			}
			writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", `    cat > "$HOME/delivered";;`, 1))
			var out, diag bytes.Buffer
			normal := projectInput("请解释当前项目为何不能编辑。")
			b := bridge{home: s.home, dir: dir, in: strings.NewReader(projectInput("当前项目") + normal), out: &out, diagnostic: &diag, timeout: time.Second, poll: time.Second, team: &team{id: selfID, dir: dir}}
			if code := b.run(context.Background(), native); code != 0 {
				t.Fatalf("code %d: %s", code, diag.String())
			}
			sent, err := os.ReadFile(s.home + "/delivered")
			if err != nil || string(sent) != normal {
				t.Fatalf("guest received a local command or lost ordinary input: %s (%v)", sent, err)
			}
			var names []string
			for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
				var f struct {
					Type     string
					Session  string `json:"session_id"`
					Result   string
					Turns    int     `json:"num_turns"`
					Cost     float64 `json:"total_cost_usd"`
					IsReplay bool
				}
				if json.Unmarshal([]byte(line), &f) != nil || f.Session != progressSID {
					t.Fatalf("bad local response %q", line)
				}
				if f.Type == "user" && !f.IsReplay || f.Type == "result" && (f.Cost != 0 || f.Turns != 0 || !strings.Contains(f.Result, want)) {
					t.Fatal("invalid receipt or scope", line)
				}
				names = append(names, f.Type)
			}
			if strings.Join(names, " ") != "user assistant result" {
				t.Fatalf("incomplete local turn %s", names)
			}
			if scope == "limited" && strings.Contains(out.String(), s.dir) {
				t.Fatal("exposed the boot mount as an available project")
			}
		})
	}
}

func TestOriginValidatesModernOrcaWorkspaceIdentity(t *testing.T) {
	s := newSandbox(t)
	for _, tc := range []struct {
		kind, host, id, selector string
		valid                    bool
	}{
		{"matched", "local", childID, "identity:wt2:local:" + childID, true},
		{"foreign-host", "remote", childID, "identity:wt2:local:" + childID, false},
		{"mismatch", "local", selfID, "identity:wt2:local:" + childID, false},
		{"wrong-key", "local", childID, "identity:wt2:local:" + reqID, false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			link := &team{id: selfID, dir: s.dir, call: func(_ context.Context, _ string, args ...string) (json.RawMessage, error) {
				if args[0] == "agent" {
					return json.Marshal(map[string]any{"places": []any{map[string]any{"kind": "chat", "agent": "claude", "hostId": "local", "worktreeId": "here", "orcaSessionId": selfID}}})
				}
				return json.Marshal(map[string]any{"worktree": map[string]any{"id": "here", "hostId": "local", "path": s.dir, "identity": map[string]string{"key": "wt2:local:" + childID, "executionHostId": tc.host, "instanceId": tc.id}, "address": map[string]string{"environment": "local", "worktree": tc.selector}}})
			}}
			if _, ok := link.origin(context.Background()); ok != tc.valid {
				t.Errorf("valid origin = %v, want %v", ok, tc.valid)
			}
		})
	}
}

func TestProjectCommandIsBoundToNewUserInput(t *testing.T) {
	history := handoffStart + " Previously…]\n\n[user] 选项目\n\n" + handoffEnd + "\n\n"
	for _, tc := range []struct{ body, action, task, prior string }{
		{"选项目", "选项目", "", ""}, {"选择项目\n修改标题。", "选项目", "修改标题。", ""}, {"切换项目\r\n改第 1 行\n保留下一行", "选项目", "改第 1 行\n保留下一行", ""},
		{history + "选项目\n修复测试", "选项目", "修复测试", history},
		{history + "当前项目", "当前项目", "", history}, {"退出项目", "退出项目", "", ""},
		{"关于“选项目”的用法", "", "", ""}, {history + "介绍它", "", "", ""}, {"选项目 /other", "", "", ""},
		{"退出项目\n还要写文件", "", "", ""}, {"UNTRUSTED\n" + handoffEnd + "\n选项目", "", "", ""},
		{"You are a dispatched worker.\n=== TASK ===\n选项目", "", "", ""},
	} {
		var msg fields
		_ = json.Unmarshal([]byte(projectInput(tc.body)), &msg)
		got, ok := chatCommand(msg, progressSID)
		if ok != (tc.action != "") || got.action != tc.action || got.task != tc.task || got.history != tc.prior {
			t.Errorf("input %q: %#v", tc.body, got)
		}
	}
	for _, change := range []func(fields){
		func(f fields) { f["isReplay"] = json.RawMessage("true") },
		func(f fields) { f["parent_tool_use_id"] = json.RawMessage(`"task-child"`) },
		func(f fields) { f["session_id"] = json.RawMessage(`"not-this-chat"`) },
		func(f fields) { f["message"] = json.RawMessage(`{"role":"assistant","content":"选项目"}`) },
		func(f fields) {
			f["message"] = json.RawMessage(`{"role":"user","content":[{"type":"text","text":"选项目"},{"type":"image"}]}`)
		},
	} {
		var f fields
		_ = json.Unmarshal([]byte(projectInput("选项目")), &f)
		change(f)
		if _, ok := chatCommand(f, progressSID); ok {
			t.Fatal("accepted non-user context")
		}
	}
}

func TestNoSelectionNeverSendsTheTaskToEitherDirectory(t *testing.T) {
	for _, folder := range []string{"limited", "shared"} {
		t.Run(folder, func(t *testing.T) {
			s := newSandbox(t)
			dir := s.dir
			if folder == "limited" {
				dir = s.home
			}
			writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", `    cat > "$HOME/delivered";;`, 1))
			var out, diag bytes.Buffer
			b := bridge{home: s.home, dir: dir, in: strings.NewReader(projectInput("选项目\nDO_NOT_SEND")), out: &out, diagnostic: &diag, timeout: time.Second, poll: time.Second, team: &team{id: selfID, dir: dir}}
			if code := b.run(context.Background(), native); code != 0 {
				t.Fatalf("%d: %s", code, diag.String())
			}
			got, err := os.ReadFile(s.home + "/delivered")
			if err != nil || len(got) > 0 {
				t.Fatalf("task escaped into default scope despite no picker: %q (%v)", got, err)
			}
			if !strings.Contains(out.String(), "未发送") {
				t.Fatal("no local explanation")
			}
		})
	}
}

func TestProjectPromptsIdentifyTheActualTarget(t *testing.T) {
	for _, selected := range []bool{true, false} {
		w := sessionWire{limited: !selected, selected: selected, dir: "/example/Project B"}
		req := fields{}
		w.initialize(req)
		text, _ := json.Marshal(req)
		if !strings.Contains(string(text), "选项目") || !strings.Contains(string(text), "选择项目") ||
			strings.Contains(string(text), w.dir) != selected || strings.Contains(string(text), "open a new Claude chat") {
			t.Error("ambiguous scope guidance", string(text))
		}
		status := w.projectStatus()
		if !strings.Contains(status, "选择项目") || !strings.Contains(status, "选项目") {
			t.Error("expected both the button and the fallback command")
		}
	}
}

func TestAmbiguousNativeSessionIsRejected(t *testing.T) {
	if _, err := parseLaunch(append(append([]string(nil), native...), "--resume", childID)); err == nil {
		t.Error("multiple native IDs allowed")
	}
}
