package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the whole bidirectional provider pipe, not just Go method calls.
// Only the guest and the app command runner are test doubles. The user's
// real Orca, Cage, home, preferences and network are not used.
func TestNestedRequestThroughProviderPipes(t *testing.T) {
	for _, approve := range []bool{true, false} {
		name := "cancel"
		if approve {
			name = "approve"
		}
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			guestScript := `
    IFS= read -r hello
    case "$hello" in *'"sdkMcpServers":["orca_team"]'*) :;;*)exit 60;;esac
    IFS= read -r task
    echo '{"type":"control_request","request_id":"tool-1","request":{"subtype":"mcp_message","server_name":"orca_team","message":{"id":7,"jsonrpc":"2.0","method":"tools/call","params":{"name":"consult","arguments":{"agent":"gemini","task":"Synthetic question"}}}}}'
    IFS= read -r result
    case "$result" in
      *'"isError":true'*) echo '{"type":"assistant","message":{"content":"declined"}}';;
      *'SIMULATED_ANSWER'*) echo '{"type":"assistant","message":{"content":"received"}}';;
      *) exit 61;;
    esac
    exit 0;;`
			writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", guestScript, 1))
			var review, sends, reads atomic.Int32
			var approved string
			caller := &team{id: selfID, dir: s.dir}
			caller.confirm = func(_ context.Context, a approval) decision {
				review.Add(1)
				approved = a.Task
				if approve && strings.HasSuffix(a.Task, "\nSynthetic question") && strings.Contains(a.Task, s.dir) && strings.Contains(a.Target, "gemini-next") {
					return permitOnce
				}
				return cancelTask
			}
			caller.call = func(ctx context.Context, in string, args ...string) (json.RawMessage, error) {
				var obj any
				switch strings.Join(args[:2], " ") {
				case "agent show":
					if args[2] == "orca_session_id:"+childID {
						obj = map[string]any{"places": []any{map[string]string{"hostId": "local", "kind": "chat", "agent": "antigravity", "worktreeId": "a", "orcaSessionId": childID}}}
						break
					}
					obj = map[string]any{"places": []any{map[string]any{"hostId": "local", "kind": "chat", "agent": "claude", "worktreeId": "a", "orcaSessionId": selfID}}}
				case "worktree show":
					obj = map[string]any{"worktree": map[string]any{"id": "a", "hostId": "local", "path": s.dir, "address": map[string]string{"environment": "local", "worktree": "id:a"}}}
				case "agent models":
					return json.RawMessage(`{"models":[{"id":"gemini-next","isDefault":true}]}`), nil
				case "agent launch":
					obj = map[string]any{"outcome": map[string]string{"kind": "structured", "sessionId": childID}, "worktreeId": "a"}
				case "agent read":
					entries := []any{}
					if reads.Add(1) == 2 {
						entries = []any{map[string]string{"kind": "message", "role": "user", "text": approved}, map[string]string{"kind": "message", "role": "assistant", "text": "SIMULATED_ANSWER"}}
					}
					obj = map[string]any{"kind": "chat", "source": "chat", "state": "done", "limited": false, "agent": "antigravity", "orcaSessionId": childID, "entries": entries}
				case "agent send":
					if argValue(args, "--text") != approved {
						return nil, errors.New("message was not approved")
					}
					sends.Add(1)
					obj = map[string]any{"receipt": map[string]string{"kind": "chat", "requestId": reqID, "orcaSessionId": childID}}
				case "agent wait":
					return json.RawMessage(`{"status":"done","outcome":"success"}`), nil
				default:
					return nil, errors.New("unexpected command")
				}
				return json.Marshal(obj)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			src, dst := io.Pipe()
			defer src.Close()
			defer dst.Close()
			go func() {
				_, _ = io.WriteString(dst, `{"type":"control_request","request_id":"i","request":{"subtype":"initialize"}}`+"\n"+prompt)
			}()
			var out, diag bytes.Buffer
			b := bridge{home: s.home, dir: s.dir, team: caller, in: src, out: &out, diagnostic: &diag, timeout: time.Second, poll: time.Second}
			code := b.run(ctx, native)
			wanted, count := "declined", int32(0)
			if approve {
				wanted = "received"
				count = 1
			}
			if code != 0 || review.Load() != 1 || sends.Load() != count || !strings.Contains(out.String(), wanted) || strings.Contains(out.String(), "mcp_message") || strings.Contains(out.String(), "SIMULATED_ANSWER") {
				t.Fatalf("wrong roundtrip %d, %q %q", code, diag.String(), out.String())
			}
		})
	}
}
