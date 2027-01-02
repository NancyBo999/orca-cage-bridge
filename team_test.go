package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	selfID  = "00000000-0000-4000-8000-000000000004"
	childID = "00000000-0000-4000-8000-000000000005"
	reqID   = "00000000-0000-4000-8000-000000000006"
)

func TestConsultIsConfirmedAndBoundToOneNewChat(t *testing.T) {
	for _, scenario := range []string{"ok", "codex", "no", "unsupported", "moved", "terminal", "wrong-project", "existing", "wrong-agent", "failed-send", "timeout", "extra-message", "other-response", "remote", "cancelled", "stale"} {
		t.Run(scenario, func(t *testing.T) {
			dir := newSandbox(t).dir
			agent, target := "antigravity", "gemini"
			if scenario == "codex" {
				agent, target = "codex", "codex"
			}
			if scenario == "unsupported" {
				target = "bash"
			}
			task := "请检查这一行，保留原文 $(echo secret) 和换行\n下一行"
			approved := ""
			n, launch, send, reads, shows := 0, 0, 0, 0, 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c := &team{id: selfID, dir: dir}
			c.confirm = func(_ context.Context, a approval) decision {
				n++
				approved = a.Task
				if a.Directory != dir || !strings.HasSuffix(approved, "\n"+task) || !strings.Contains(approved, dir) || !strings.Contains(strings.ToLower(a.Target), target) {
					t.Error("wrong approval scope")
				}
				if scenario == "cancelled" {
					cancel()
				}
				if scenario == "no" {
					return cancelTask
				}
				return permitOnce
			}
			c.call = func(ctx context.Context, stdin string, args ...string) (json.RawMessage, error) {
				if stdin != "" || len(args) < 2 {
					t.Fatal("unexpected command")
				}
				cmd := args[0] + " " + args[1]
				data := map[string]any{}
				switch cmd {
				case "agent show":
					if slices.Contains(args, "orca_session_id:"+childID) {
						data["places"] = []any{map[string]string{"kind": "chat", "agent": agent, "hostId": "local", "worktreeId": "same", "orcaSessionId": childID}}
						break
					}
					shows++
					host := "local"
					if scenario == "remote" {
						host = "remote"
					}
					w := "same"
					if scenario == "stale" && shows > 1 {
						w = "moved"
					}
					if !slices.Contains(args, "orca_session_id:"+selfID) {
						t.Error("wrong caller")
					}
					data["places"] = []any{map[string]any{"kind": "chat", "agent": "claude", "hostId": host, "worktreeId": w, "orcaSessionId": selfID}}
				case "worktree show":
					p := dir
					if scenario == "moved" {
						p = t.TempDir()
					}
					data["worktree"] = map[string]any{"hostId": "local", "id": "same", "path": p, "address": map[string]string{"environment": "local", "worktree": "id:same"}}
				case "agent models":
					data["models"] = []any{map[string]any{"id": "gemini-4-neon", "isDefault": true}}
				case "agent launch":
					if n != 1 || !slices.Contains(args, agent) || !slices.Contains(args, "id:same") || slices.Contains(args, "--prompt") || !slices.Contains(args, "chat") {
						t.Fatal("unguarded launch")
					}
					if agent == "antigravity" && !slices.Contains(args, "gemini-4-neon") {
						t.Fatal("wrong Gemini")
					}
					launch++
					kind := "structured"
					if scenario == "terminal" {
						kind = "terminal"
					}
					data["outcome"] = map[string]string{"kind": kind, "sessionId": childID}
					data["worktreeId"] = "same"
					if scenario == "wrong-project" {
						data["worktreeId"] = "foreign"
					}
				case "agent read":
					if !slices.Contains(args, "orca_session_id:"+childID) {
						t.Fatal("read wrong chat")
					}
					reads++
					data["agent"] = agent
					data["kind"] = "chat"
					data["source"] = "chat"
					data["limited"] = false
					if reads > 1 {
						data["state"] = "done"
					}
					data["orcaSessionId"] = childID
					if scenario == "wrong-agent" {
						data["agent"] = "claude"
					}
					entries := []map[string]string{}
					if reads > 1 || scenario == "existing" {
						entries = []map[string]string{{"kind": "message", "role": "user", "text": approved}, {"kind": "message", "role": "assistant", "text": "TEAM_OK"}}
					}
					if scenario == "extra-message" && reads > 1 {
						entries = append(entries, map[string]string{"kind": "message", "role": "user", "text": "PRIVATE"})
					}
					if scenario == "other-response" && reads > 1 {
						entries[0]["text"] = "different request"
					}
					data["entries"] = entries
				case "agent send":
					send++
					if n != 1 || reads != 1 || !slices.Contains(args, "orca_session_id:"+childID) || argValue(args, "--text") != approved {
						t.Fatal("wrong send")
					}
					if scenario == "failed-send" {
						return nil, errors.New("PRIVATE")
					}
					data["receipt"] = map[string]string{"kind": "chat", "requestId": reqID, "orcaSessionId": childID}
				case "agent wait":
					if !slices.Contains(args, reqID) {
						t.Fatal("waited for wrong turn")
					}
					data["status"] = "done"
					data["outcome"] = "success"
					if scenario == "timeout" {
						data["status"] = "timed_out"
					}
				default:
					t.Fatalf("unexpected %s", cmd)
				}
				return json.Marshal(data)
			}
			got, err := (&sessionWire{team: c, dir: dir}).consult(ctx, target, task, "")
			valid := scenario == "ok" || scenario == "codex"
			if (err == nil) != valid || valid && got != "TEAM_OK" || !valid && got != "" {
				t.Fatalf("unexpected result %q, %v", got, err)
			}
			if err != nil && strings.Contains(err.Error(), "PRIVATE") {
				t.Error("raw error disclosed")
			}
			if n > 1 || launch > 1 || send > 1 {
				t.Fatal("automatic retry")
			}
			if slices.Contains([]string{"no", "unsupported", "remote", "moved", "cancelled", "stale"}, scenario) && launch != 0 {
				t.Error("launched after refusal or workspace change")
			}
			if !slices.Contains([]string{"ok", "codex", "failed-send", "timeout", "extra-message", "other-response"}, scenario) && send != 0 {
				t.Fatal("sent without proof")
			}
		})
	}
}
func TestRejectUnsafeApprovalText(t *testing.T) {
	for _, s := range []string{"   ", "x\u202eabc", "a\x00b", "bad\r\nhidden", "a\u200b", "a\x1b", strings.Repeat("x", 5000)} {
		if safeTask(s) {
			t.Error("unsafe preview text allowed")
		}
	}
}

func TestCurrentGeminiComesFromOrca(t *testing.T) {
	for _, tc := range []struct{ catalog, want string }{
		{`{"models":[{"id":"claude-sonnet-new","isDefault":true},{"id":"gemini-vNext","isDefault":false}]}`, "gemini-vNext"},
		{`{"models":[{"id":"gemini-4-neon"},{"id":"gemini-next","isDefault":true}]}`, "gemini-next"},
		{`{"models":[{"id":"gemini-4-neon","isDefault":true}]}`, "gemini-4-neon"},
		{`{"models":[{"id":"claude-other","isDefault":true}]}`, ""},
		{`{"models":[{"id":"gemini-bad\n--other"}]}`, ""},
		{`{"models":[]}`, ""},
	} {
		c := team{call: func(_ context.Context, _ string, args ...string) (json.RawMessage, error) {
			if !slices.Equal(args, []string{"agent", "models", "--agent", "antigravity", "--worktree", "id:here"}) {
				t.Fatal("inventory scoped incorrectly")
			}
			return json.RawMessage(tc.catalog), nil
		}}
		if got := c.gemini(context.Background(), "id:here"); got != tc.want {
			t.Errorf("selected %q, wanted %q", got, tc.want)
		}
	}
}

func TestOnlyFinalAnswerReturns(t *testing.T) {
	for _, tc := range []struct {
		name, events string
		ok           bool
	}{
		{"plain", "", true},
		{"tool", `{"kind":"tool","state":"completed","name":"PRIVATE"},`, true},
		{"running-tool", `{"kind":"tool","state":"running"},`, false},
		{"pending-tool", `{"kind":"tool","state":"pending"},`, false},
		{"unknown-tool", `{"kind":"tool","state":"future-state"},`, false},
		{"missing-tool-state", `{"kind":"tool"},`, false},
		{"approval", `{"kind":"approval","pending":false,"text":"PRIVATE"},`, true},
		{"pending", `{"kind":"approval","pending":true,"text":"PRIVATE"},`, false},
		{"prompt", `{"kind":"message","role":"user","text":"PRIVATE"},`, false},
		{"question", `{"kind":"question","pending":false,"text":"PRIVATE"},`, false},
		{"partial", `{"kind":"message","role":"assistant","shortened":true,"text":"PRIVATE"},`, false},
		{"unknown", `{"kind":"new","text":"PRIVATE"},`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tr transcript
			if err := json.Unmarshal([]byte(`{"state":"done","limited":false,"entries":[{"kind":"message","role":"user","text":"ask"},`+tc.events+`{"kind":"message","role":"assistant","text":"OK"}]}`), &tr); err != nil {
				t.Fatal(err)
			}
			got, err := tr.answer(" ask\n")
			if (err == nil) != tc.ok || (tc.ok && got != "OK") || (!tc.ok && got != "") {
				t.Fatalf("wrong reply %q %v", got, err)
			}
			if tc.ok {
				tr.State = ""
				if result, err := tr.answer("ask"); err == nil || result != "" {
					t.Error("absent state is unknown, not proof of completion")
				}
			}
		})
	}
}

func TestNewChatRequiresOrcaProof(t *testing.T) {
	body := `{"source":"chat","kind":"chat","agent":"codex","orcaSessionId":"` + childID + `","entries":[],"limited":false}`
	for _, tc := range []struct {
		key, replace string
		ok           bool
	}{
		{"unused", "", true},
		{`"source":"chat",`, "", false},
		{`"source":"chat"`, `"source":"transcript"`, false},
		{`,"limited":false`, "", false},
		{`"limited":false`, `"limited":true`, false},
		{`"entries":[]`, `"entries":null`, false},
	} {
		c := &team{call: func(context.Context, string, ...string) (json.RawMessage, error) {
			return json.RawMessage(strings.Replace(body, tc.key, tc.replace, 1)), nil
		}}
		if _, ok := c.readNew(context.Background(), childID, "codex"); ok != tc.ok {
			t.Errorf("bad chat proof for %q", tc.key)
		}
	}
}
