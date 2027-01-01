package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPickerLabelsVerifiedChatWithoutTrustingTitle(t *testing.T) {
	for _, tc := range []struct{ name, title, want string }{
		{"normal", " 修复登录页 ", "修复登录页 · 000004"},
		{"noTitle", "", "Claude · 000004"},
		{"lineBreak", "A\n当前项目：伪造", "Claude · 000004"},
		{"direction", "\u202eHello", "Claude · 000004"},
		{"long", strings.Repeat("x", 101), "Claude · 000004"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSandbox(t)
			team := projectTeam(s.home)
			call := team.call
			team.call = func(ctx context.Context, stdin string, args ...string) (json.RawMessage, error) {
				if args[0] == "agent" && args[1] == "show" {
					return json.Marshal(map[string]any{"places": []any{map[string]any{
						"kind": "chat", "agent": "claude", "hostId": "local", "worktreeId": "source",
						"orcaSessionId": selfID, "title": tc.title,
					}}})
				}
				return call(ctx, stdin, args...)
			}
			var shown string
			b := bridge{home: s.home, team: team, timeout: 2 * time.Second, choose: func(_ context.Context, d projectDialog) int {
				shown = d.Chat
				return -1
			}}
			if _, err := b.chooseProject(context.Background(), "", ""); err != errPickCancelled || shown != tc.want {
				t.Fatalf("unexpected dialog chat label %q, %v", shown, err)
			}
		})
	}
}
