package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	progressSID   = "00000000-0000-4000-8000-000000000001"
	progressUser  = "00000000-0000-4000-8000-000000000002"
	startMessage  = `"type":"stream_event","user_message_uuid":"` + progressUser + `","event":{"type":"message_start","message":{"id":"msg_example","role":"assistant"}}`
	startThought  = `"type":"stream_event","event":{"type":"content_block_start","index":2,"content_block":{"type":"thinking","thinking":"","signature":""}}`
	emptyThought  = `"type":"stream_event","event":{"type":"content_block_delta","index":2,"delta":{"type":"thinking_delta","thinking":"","estimated_tokens":50}}`
	summaryChunk  = `"type":"stream_event","event":{"type":"content_block_delta","index":2,"delta":{"type":"thinking_delta","thinking":"SAMPLE_SUMMARY"}}`
	signedSummary = `"type":"assistant","message":{"id":"msg_example","role":"assistant","content":[{"type":"thinking","thinking":"SAMPLE_SUMMARY","signature":"PRIVATE"}]}`
	doneFrame     = `"type":"result","subtype":"success","result":"SAMPLE_ANSWER"`
)

func progressFixture(body string) string {
	return `{"session_id":"` + progressSID + `","uuid":"01234567-1111-4123-a222-12345678abcd","parent_tool_use_id":null,` + body + `}`
}
func estimate(n int) string {
	return fmt.Sprintf(`"type":"system","subtype":"thinking_tokens","user_message_uuid":"%s","estimated_tokens":%d`, progressUser, n)
}

// Exercise the native relay over real pipes. Match original frames byte for
// byte and return only display additions, keyed to the preceding guest frame.
func progressReplay(t *testing.T, args []string, limited, local bool, frames []string) map[int]string {
	t.Helper()
	s := newSandbox(t)
	writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", `    printf '%s\n' "$@" > "$HOME/flags"
    cat > "$HOME/input"
    cat "$HOME/frames";;`, 1))
	writeFile(t, s.home+"/frames", strings.Join(frames, "\n")+"\n")
	var output, diag bytes.Buffer
	b := bridge{dir: s.dir, home: s.home, in: strings.NewReader(prompt), out: &output, diagnostic: &diag, timeout: time.Second, poll: time.Second}
	if limited {
		b.dir = s.home
	}
	if local {
		b.team = &team{id: selfID, dir: b.dir}
	}
	if code := b.run(context.Background(), args); code != 0 {
		t.Fatalf("relay %d: %s", code, diag.String())
	}
	guest, _ := os.ReadFile(s.home + "/input")
	flags, _ := os.ReadFile(s.home + "/flags")
	if string(guest) != prompt || bytes.Contains(flags, []byte("bridge-progress")) || diag.Len() != 0 {
		t.Fatal("progress leaked to guest or stderr")
	}
	added := map[int]string{}
	ids := map[string]bool{}
	next := 0
	for _, line := range strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n") {
		if next < len(frames) && frames[next] == line {
			next++
			continue
		}
		var frame struct {
			Type, UUID string
			SID        string          `json:"session_id"`
			Parent     json.RawMessage `json:"parent_tool_use_id"`
			Event      struct {
				Type  string
				Index int
				Delta struct{ Type, Thinking string }
			}
		}
		if json.Unmarshal([]byte(line), &frame) != nil || frame.Type != "stream_event" || frame.SID != progressSID || !sessionID.MatchString(frame.UUID) || ids[frame.UUID] || string(frame.Parent) != "null" || frame.Event.Type != "content_block_delta" || frame.Event.Index != 2 || frame.Event.Delta.Type != "thinking_delta" || strings.Contains(line, "PRIVATE") || strings.Contains(line, "SAMPLE") {
			t.Fatalf("changed original or unrelated display frame %s", line)
		}
		ids[frame.UUID] = true
		added[next-1] += frame.Event.Delta.Thinking
	}
	if next != len(frames) {
		t.Fatal("original frames were dropped")
	}
	return added
}

func TestNativeThinkingBeforeSummary(t *testing.T) {
	for _, limited := range []bool{true, false} {
		frames := []string{}
		for _, body := range []string{startMessage, startThought, estimate(50), emptyThought, estimate(50), estimate(49), estimate(2200), summaryChunk, estimate(9900), signedSummary, doneFrame} {
			frames = append(frames, progressFixture(body))
		}
		added := progressReplay(t, native, limited, true, frames)
		if !strings.Contains(added[1], "Cage") || strings.Contains(added[1], "纯聊天") != limited ||
			strings.Contains(added[1], "选择项目") != limited || !strings.Contains(added[2], "50") || !strings.Contains(added[6], "2200") {
			t.Fatalf("no native progress before summary: %#v", added)
		}
		for i, text := range added {
			if i != 1 && i != 2 && i != 6 && strings.TrimSpace(text) != "" {
				t.Fatalf("duplicated or stale progress after frame %d: %s", i, text)
			}
		}
	}
}

func TestNativeThinkingOptionalAndIsolated(t *testing.T) {
	frames := []string{progressFixture(startMessage), progressFixture(startThought), progressFixture(estimate(50))}
	omit := slices.Clone(native)
	omit[slices.Index(omit, "summarized")] = "omitted"
	for _, tc := range []struct {
		name  string
		args  []string
		local bool
	}{
		{"outside-orca", native, false},
		{"disabled", append(slices.Clone(native), "--no-bridge-progress"), true},
		{"hidden", omit, true},
		{"no-partial-output", slices.Delete(slices.Clone(native), 7, 8), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(progressReplay(t, tc.args, false, tc.local, frames)) != 0 {
				t.Fatal("expected plain transport")
			}
		})
	}
}

func TestThinkingBoundsAndCancellation(t *testing.T) {
	frames := []string{
		progressFixture(startMessage),
		strings.Replace(progressFixture(startThought), `"parent_tool_use_id":null`, `"parent_tool_use_id":"child"`, 1),
		progressFixture(estimate(70)),
		progressFixture(strings.Replace(startThought, `"type":"thinking"`, `"type":"redacted_thinking","data":"PRIVATE"`, 1)),
		progressFixture(startThought),
		strings.Replace(progressFixture(estimate(1000)), progressUser, "another-turn", 1),
		strings.Replace(progressFixture(estimate(2000)), progressSID, "another-session", 1),
		progressFixture(estimate(-5)),
		progressFixture(`"type":"result","subtype":"error_during_execution","is_error":true`),
		progressFixture(estimate(3000)),
		progressFixture(startThought),
		progressFixture(startMessage),
		progressFixture(startThought),
		progressFixture(estimate(80)),
		progressFixture(`"type":"stream_event","event":{"type":"content_block_stop","index":2}`),
		progressFixture(estimate(4000)),
	}
	added := progressReplay(t, native, false, true, frames)
	if len(added) != 3 || added[4] == "" || added[12] == "" || !strings.Contains(added[13], "80") {
		t.Fatalf("wrong block lifetime: %#v", added)
	}
}

func TestProgressStopAndResumeInSameProcess(t *testing.T) {
	for _, subtype := range []string{"interrupt", "set_max_thinking_tokens"} {
		t.Run(subtype, func(t *testing.T) {
			var out bytes.Buffer
			w := &sessionWire{sdk: &frameWriter{dst: &out}, progress: &thinkingProgress{session: progressSID}}
			receive := func(body string) {
				t.Helper()
				if err := w.receive([]byte(progressFixture(body))); err != nil {
					t.Fatal(err)
				}
			}
			input := func(line string) {
				t.Helper()
				got, err := filterSessionLine([]byte(line), false, w)
				if err != nil || string(got) != line {
					t.Fatalf("control or user frame altered: %v", err)
				}
			}
			receive(startMessage)
			receive(startThought)
			if !strings.Contains(out.String(), "Cage") {
				t.Fatal("didn't start")
			}
			out.Reset()
			if subtype == "interrupt" {
				input(`{"type":"control_request","request_id":"i","request":{"subtype":"interrupt"}}`)
				input(prompt)
			} else {
				input(`{"type":"control_request","request_id":"h","request":{"subtype":"set_max_thinking_tokens","thinking_display":"omitted"}}`)
			}
			receive(estimate(2500)) // a late sample, before the next message_start
			receive(startThought)
			if strings.Count(out.String(), "\n") != 2 {
				t.Fatal("progress from a stopped or hidden block was published")
			}
			out.Reset()
			receive(startMessage)
			receive(startThought)
			if strings.Contains(out.String(), "Cage") != (subtype == "interrupt") {
				t.Fatal("display policy not respected on next turn")
			}
		})
	}
}

func TestProgressStreamOnlyEstimateAndSignedSummary(t *testing.T) {
	resume := slices.Clone(native)
	at := slices.Index(resume, "--session-id="+progressSID)
	resume[at] = "--resume=" + progressSID
	delta := func(n int) string {
		return progressFixture(strings.Replace(emptyThought, ":50}", fmt.Sprintf(":%d}", n), 1))
	}
	frames := []string{
		progressFixture(startMessage), progressFixture(startThought), delta(50), delta(650),
		progressFixture(estimate(700)), delta(650), progressFixture(estimate(1350)),
		progressFixture(summaryChunk), progressFixture(signedSummary), progressFixture(doneFrame),
	}
	added := progressReplay(t, resume, true, true, frames)
	if !strings.Contains(added[2], "50") || !strings.Contains(added[3], "700") || added[4] != "" || added[5] != "" || !strings.Contains(added[6], "1350") || !strings.HasSuffix(added[6], "\n\n") {
		t.Fatalf("incorrect count or summary boundary: %#v", added)
	}
}

func TestProgressDoesNotInventSteps(t *testing.T) {
	for _, body := range []string{
		strings.Replace(startThought, `"type":"thinking"`, `"type":"text"`, 1),
		strings.Replace(startThought, `"thinking":""`, `"thinking":"SAMPLE_SUMMARY"`, 1),
		strings.Replace(startThought, `"index":2`, `"index":-1`, 1),
		strings.Replace(startThought, `"type":"thinking"`, `"type":"tool_use"`, 1),
	} {
		frames := []string{progressFixture(startMessage), progressFixture(body), progressFixture(estimate(100)), progressFixture(doneFrame)}
		if len(progressReplay(t, native, false, true, frames)) != 0 {
			t.Fatal("annotated nonempty or nonthinking content")
		}
	}
}
