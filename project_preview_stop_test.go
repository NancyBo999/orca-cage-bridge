package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPastedCodeIsPreviewedAndDeliveredExactly(t *testing.T) {
	s := newSandbox(t)
	target := addShare(t, s, "code target")
	previews := make(chan string, 8)
	r := openPickerChat(t, s, s.home, func(_ context.Context, d projectDialog) int {
		previews <- d.Task
		return slices.Index(d.Paths, target)
	}, native)
	r.send(t, initFixture)
	// Hidden or ambiguous text is still refused before any dialog opens.
	for _, bad := range []string{"a\u202eb", "a\u200bb", "a\u2028b", "a\x1b[2Jb", "a\x00b", "a\rb", "x\r", "\t\u202eabc"} {
		reply := r.send(t, projectInput("选项目\n"+bad))
		if len(previews) != 0 || !strings.Contains(reply.text("result"), "未发送") {
			t.Fatalf("unsafe task reached the preview: %q", bad)
		}
	}
	if safeTask("a\tb") {
		t.Error("consult and report limits must not change")
	}
	want := "    修正这段代码\nfunc main() {\n\tprintln(\"hi\")\n}"
	r.send(t, projectInput("选项目\r\n"+strings.ReplaceAll(want, "\n", "\r\n")))
	select {
	case got := <-previews:
		if got != want {
			t.Fatalf("misleading preview %q", got)
		}
	default:
		t.Fatal("code was refused before the preview")
	}
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if len(users) != 1 || users[0].Cwd != target {
		t.Fatalf("wrong delivery %+v", users)
	}
	var parts []fields
	if json.Unmarshal(users[0].Msg["content"], &parts) != nil || len(parts) != 1 || parts[0].text("text") != want {
		t.Fatalf("delivered text differs from the preview: %s", users[0].Msg["content"])
	}
}

// Stop must be seen even when other controls are queued ahead of it while the
// replacement guest is still initializing.
func TestStopBehindQueuedControlsCancelsSelectedTask(t *testing.T) {
	s, r, release := holdProjectRestore(t)
	burst := ""
	for _, id := range []string{"usage-1", "usage-2", "usage-3"} {
		burst += `{"type":"control_request","request_id":"` + id + `","request":{"subtype":"get_context_usage"}}` + "\n"
	}
	burst += `{"type":"control_request","request_id":"stop","request":{"subtype":"interrupt"}}` + "\n"
	if _, err := io.WriteString(r.in, burst); err != nil {
		t.Fatal(err)
	}
	// The pipe accepts this blank line only after the whole burst was scanned.
	// A blocked scanner cannot see Stop until after the task starts.
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		_, _ = io.WriteString(r.in, "\n")
	}()
	select {
	case <-scanned:
	case <-time.After(time.Second):
		t.Fatal("Stop was still queued behind the earlier controls")
	}
	writeFile(t, release, "")
	result := ""
	for {
		raw, err := r.out.ReadBytes('\n')
		if err != nil {
			t.Fatalf("chat closed after Stop: %v", err)
		}
		var f, response fields
		if json.Unmarshal(raw, &f) != nil {
			t.Fatalf("invalid row %s", raw)
		}
		if f.text("type") == "result" {
			result += f.text("result")
		}
		if json.Unmarshal(f["response"], &response) == nil && response.text("request_id") == "stop" {
			break
		}
	}
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if len(users) != 0 || !strings.Contains(result, "已停止") {
		t.Fatalf("stopped task was delivered: %d, %q", len(users), result)
	}
}

func TestStoppedTaskSkipsProjectRechecks(t *testing.T) {
	dir := t.TempDir()
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	link := &team{id: selfID, dir: dir, call: func(context.Context, string, ...string) (json.RawMessage, error) {
		calls++
		return nil, errHost
	}}
	p := &projectSession{bridge: bridge{team: link}, selected: &projectScope{dir: dir, info: info}}
	p.stops.Add(1)
	var sdk, guest bytes.Buffer
	w := &sessionWire{ctx: context.Background(), sdk: &frameWriter{dst: &sdk}, guest: &frameWriter{dst: &guest}, selected: true, dir: dir, session: progressSID}
	raw := []byte(strings.TrimSpace(projectInput("DO_NOT_SEND")))
	var m fields
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if err := p.forward(w, raw, m, 0); err != nil || calls != 0 || guest.Len() != 0 || !strings.Contains(sdk.String(), "已停止") {
		t.Fatalf("stopped task was rechecked or delivered: calls=%d err=%v", calls, err)
	}
}

func TestDetachWithTrailingTaskIsRefusedLocally(t *testing.T) {
	s := newSandbox(t)
	r := openPickerChat(t, s, s.dir, func(context.Context, projectDialog) int { return -1 }, native)
	r.send(t, initFixture)
	history := handoffStart + " Previous messages]\nHISTORY\n" + handoffEnd + "\n\n"
	for _, body := range []string{"退出项目\n请删除文件", "退出项目\r\n请修改文件", history + "退出项目\n请看旧目录"} {
		reply := r.send(t, projectInput(body))
		if !strings.Contains(reply.text("result"), "未发送") || !strings.Contains(reply.text("result"), "单独") {
			t.Errorf("ambiguous receipt %q", reply.text("result"))
		}
	}
	var f fields
	_ = json.Unmarshal([]byte(projectInput("退出项目")), &f)
	f["message"] = json.RawMessage(`{"role":"user","content":[{"type":"image"},{"type":"text","text":"退出项目\n请删除文件"}]}`)
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	reply := r.send(t, string(raw))
	if !strings.Contains(reply.text("result"), "未发送") {
		t.Error("did not refuse attached task")
	}
	r.send(t, projectInput("下一条消息"))
	r.finish(t)
	_, turns, _ := deliveries(t, s)
	if len(turns) != 1 {
		t.Fatalf("unexpected model turns: %d", len(turns))
	}
	var parts []fields
	if json.Unmarshal(turns[0].Msg["content"], &parts) != nil || len(parts) != 1 || parts[0].text("text") != history+"下一条消息" {
		t.Error("The next prompt lost its context or included a rejected task")
	}
}
