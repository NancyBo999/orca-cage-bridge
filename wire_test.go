package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func rpcFrame(id, server, method, params string) []byte {
	return []byte(`{"type":"control_request","request_id":"` + id + `","request":{"subtype":"mcp_message","server_name":"` + server + `","message":{"id":1,"jsonrpc":"2.0","method":"` + method + `","params":` + params + `}}}`)
}
func TestTeamHandshakeAndDeniedRequests(t *testing.T) {
	var guest, sdk bytes.Buffer
	link := &sessionWire{ctx: context.Background(), sdk: &frameWriter{dst: &sdk}, guest: &frameWriter{dst: &guest}, team: &team{}}
	for i, line := range [][]byte{
		rpcFrame("intro", "orca_team", "initialize", `{"protocolVersion":"2025-06-18"}`),
		rpcFrame("tools", "orca_team", "tools/list", `{}`),
		rpcFrame("blocked", "other", "tools/call", `{"name":"exec","arguments":{"command":"PRIVATE"}}`),
		rpcFrame("call", "orca_team", "tools/call", `{"name":"consult","arguments":{"agent":"evil","task":"PRIVATE"}}`),
		rpcFrame("extra", "orca_team", "tools/call", `{"name":"consult","arguments":{"agent":"gemini","task":"task","cwd":"PRIVATE"}}`),
		rpcFrame("no-task", "orca_team", "tools/call", `{"name":"report","arguments":{"outcome":"succeeded","summary":"PRIVATE"}}`),
	} {
		guest.Reset()
		if err := link.receive(line); err != nil {
			t.Fatal(err)
		}
		link.wait()
		s := guest.String()
		if !json.Valid(guest.Bytes()) || !strings.Contains(s, "control_response") || strings.Contains(s, "PRIVATE") || sdk.Len() > 0 {
			t.Fatal("MCP message escaped", s)
		}
		if i == 1 && (!strings.Contains(s, "consult") || !strings.Contains(s, "report")) {
			t.Fatal("missing tools")
		}
		if i >= 3 && !strings.Contains(s, `"isError":true`) {
			t.Error("accepted invalid tool call", s)
		}
	}
	output := []byte(`{"type":"assistant","message":{"content":"mcp_message"}}`)
	if err := link.receive(output); err != nil || sdk.String() != string(output)+"\n" {
		t.Fatal("lost regular output")
	}
}
func TestOnlyBoundLocalWorkerCanReport(t *testing.T) {
	for _, mode := range []string{"ok", "other", "done", "cross", "fake", "remote", "decline", "changed", "settled-later", "bad-body", "with-image", "accepting", "unclaimed", "decline-note", "stop-during-approval"} {
		t.Run(mode, func(t *testing.T) {
			s := newSandbox(t)
			c := &team{id: selfID, dir: s.dir}
			sent, reviewed, checks := 0, 0, 0
			c.confirm = func(_ context.Context, a approval) decision {
				reviewed++
				if !a.Incoming || a.Target != "Codex" || a.Directory != s.dir || a.Task != "Synthetic" {
					t.Error("the displayed scope must match the actual inbound task")
				}
				if mode == "decline-note" {
					return declineWithNotice
				}
				if mode == "decline" {
					return cancelTask
				}
				return permitOnce
			}
			c.call = func(ctx context.Context, stdin string, args ...string) (json.RawMessage, error) {
				var result any
				switch strings.Join(args[:2], " ") {
				case "agent show":
					who, w, a := selfID, "same", "claude"
					if args[2] == "orca_session_id:"+childID {
						who, a = childID, "codex"
						if mode == "cross" {
							w = "other"
						}
					}
					result = map[string]any{"places": []any{map[string]any{"hostId": "local", "agent": a, "kind": "chat", "worktreeId": w, "orcaSessionId": who}}}
				case "worktree show":
					result = map[string]any{"worktree": map[string]any{"path": s.dir, "id": "same", "hostId": "local", "address": map[string]any{"environment": "local", "worktree": "id:same"}}}
				case "orchestration dispatch-show":
					checks++
					owner, st, scope := selfID, "dispatched", `{"kind":"local","hostId":"local"}`
					if (mode == "accepting" && checks < 3) || mode == "unclaimed" {
						st = "pending"
					}
					if mode == "other" {
						owner = childID
					}
					if mode == "done" || (mode == "changed" && checks >= 2) || (mode == "settled-later" && checks >= 3) {
						st = "completed"
					}
					if mode == "remote" {
						scope = `{"kind":"remote"}`
					}
					result = map[string]any{"dispatch": map[string]any{"id": "ctx_0123456789ab", "task_id": "task_0123456789ab", "status": st, "host_scope": scope, "assignee_orca_session_id": owner, "creator_orca_session_id": childID}}
				case "orchestration send":
					want := "RESULT"
					if mode == "decline-note" {
						want = refusalSummary
					}
					if stdin != want || strings.Contains(strings.Join(args, " "), "--to") || !strings.Contains(strings.Join(args, " "), "--type worker_done") {
						t.Fatal("explicit destination or wrong body")
					}
					sent++
					result = map[string]any{"delivered": true}
				default:
					t.Fatal("unapproved operation")
				}
				return json.Marshal(result)
			}
			link := &sessionWire{ctx: context.Background(), team: c}
			msg := "You are working inside Orca, a multi-agent IDE. You are a dispatched worker.\nYour Orca session ID is: orca_session_id:" + selfID + "\n--task-id task_0123456789ab --dispatch-id ctx_0123456789ab\n=== TASK ===\nSynthetic"
			if mode == "fake" {
				msg = "ordinary user message"
			}
			if mode == "bad-body" {
				msg += "\u202e"
			}
			blocks := []any{map[string]any{"type": "text", "text": msg}}
			if mode == "with-image" {
				blocks = append(blocks, map[string]string{"type": "image"})
			}
			line, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": blocks}})
			if mode == "stop-during-approval" {
				p := &projectSession{marks: chatMarkers{local: chatMarker(s.home + "/local")}}
				var replies, guest bytes.Buffer
				link.sdk, link.guest, link.controls = &frameWriter{dst: &replies}, &frameWriter{dst: &guest}, &p.controls
				c.confirm = func(context.Context, approval) decision {
					p.stops.Add(1) // Stop reached the scanner before the Mac answer.
					return permitOnce
				}
				var frame fields
				if err := json.Unmarshal(line, &frame); err != nil {
					t.Fatal(err)
				}
				_ = p.forward(link, line, frame, 0)
				if guest.Len() != 0 || p.resume || !p.marks.local.exists() || sent != 0 || link.pending.id != "" || bytes.Contains(replies.Bytes(), []byte("Synthetic")) {
					t.Fatal("stopped approval released a task, leaked it or retained reporting rights")
				}
				return
			}
			if mode == "decline" || mode == "decline-note" {
				var replies, guest bytes.Buffer
				link.sdk = &frameWriter{dst: &replies}
				link.guest = &frameWriter{dst: &guest}
				var err error
				if mode == "decline-note" {
					// A local refusal must not leave the chat waiting for a result
					// from a model that never received the task.
					p := &projectSession{marks: chatMarkers{local: chatMarker(s.home + "/local")}}
					p.controls.prefs = map[string]fields{"initialize": {}}
					link.controls = &p.controls
					var frame fields
					if err := json.Unmarshal(line, &frame); err != nil {
						t.Fatal(err)
					}
					err = p.forward(link, line, frame, 0)
					if p.resume || !p.marks.local.exists() || !p.controls.ready() || !link.canChoose() {
						t.Errorf("local refusal blocked project selection or created a false resume: resume=%v marked=%v ready=%v selectable=%v", p.resume, p.marks.local.exists(), p.controls.ready(), link.canChoose())
					}
					replacement := &sessionWire{ctx: link.ctx, team: c, controls: link.controls}
					if _, e := filterSessionLine(line, false, replacement); e != errInbound || reviewed != 1 {
						t.Error("previously declined task could be submitted again after switching projects")
					}
				} else {
					err = forwardInput(bytes.NewReader(line), false, link)
				}
				if (err == errInbound) != (mode == "decline") || (err != nil && err != errInbound) {
					t.Fatalf("wrong local stop %v", err)
				}
				if guest.Len() != 0 || reviewed != 1 || sent > 1 || (sent == 1) != (mode == "decline-note") {
					t.Fatalf("declined worker received content or sent an unapproved notice %d", sent)
				}
				var ack, result fields
				dec := json.NewDecoder(&replies)
				if mode == "decline-note" && (dec.Decode(&ack) != nil || string(ack["isReplay"]) != "true") {
					t.Error("refusal notice has no receipt")
				}
				if dec.Decode(&result) != nil || result.text("type") != "result" || string(result["is_error"]) != "true" || string(result["num_turns"]) != "0" || bytes.Contains(result["errors"], []byte("Synthetic")) {
					t.Fatalf("no local error acknowledgement %s", replies.String())
				}
				if _, err := link.report(link.ctx, "succeeded", "RESULT"); err == nil {
					t.Error("declined message still owns a report")
				}
				return
			}
			frame, gateErr := filterSessionLine(line, false, link)
			pass := mode == "ok" || mode == "fake" || mode == "settled-later" || mode == "accepting" || mode == "unclaimed"
			if (gateErr == nil) != pass || (len(frame) > 0) != pass {
				t.Errorf("inbound gate forwarded=%t err=%v", len(frame) > 0, gateErr)
			}
			asked := mode == "ok" || mode == "decline" || mode == "changed" || mode == "settled-later" || mode == "accepting" || mode == "unclaimed"
			if reviewed > 1 || (reviewed == 1) != asked {
				t.Errorf("wrong review count %d", reviewed)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, err := link.report(ctx, "succeeded", "RESULT")
			canReport := mode == "ok" || mode == "accepting"
			if (err == nil) != canReport || sent > 1 || sent > 0 && !canReport {
				t.Fatalf("reported outside task %s %d %v", mode, sent, err)
			}
			if _, err = link.report(ctx, "succeeded", "RESULT"); err == nil || sent > 1 {
				t.Error("duplicate report")
			}
			if mode == "ok" {
				if again, e := filterSessionLine(line, false, link); e == nil || len(again) != 0 || reviewed != 1 {
					t.Error("replayed a completed dispatch")
				}
			}
		})
	}
}
