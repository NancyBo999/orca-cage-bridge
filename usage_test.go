package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func usageFixture(t *testing.T, s sandbox, when int64) string {
	t.Helper()
	body := fmt.Sprintf(`{"protocol":1,"status":"completed","config_path":"%s/.claude-cage/config.json","data":{
	"default_account":"PRIVATE-02","accounts":[{"id":"other","enabled":true,"status":"ready","quota":{"five_hour":{"used_percentage":22}}},
	{"id":"PRIVATE-02","enabled":true,"status":"ready","label":"PRIVATE","usage_status":"reported","usage_checked_at":%d,
	"quota":{"five_hour":{"used_percentage":100,"observed_at":%d,"resets_at":%d},
	"seven_day":{"used_percentage":0,"observed_at":%d,"resets_at":%d}}}]}}`, s.home, when, when, when+3600, when, when+86400)
	writeFile(t, s.home+"/roster", body)
	fake, err := os.ReadFile(s.bin)
	if err != nil {
		t.Fatal(err)
	}
	op := `    if test "$3" = claude-accounts.change; then
        test "$8" = --input && test "$9" = - || exit 50
        cat >>"$HOME/actions"; echo >>"$HOME/actions"
        test ! -e "$HOME/failed" || exit 3
        test ! -e "$HOME/next" || cp "$HOME/next" "$HOME/roster"
        printf '{"protocol":1,"status":"completed","config_path":"%s/.claude-cage/config.json","data":{}}\n' "$HOME"
        exit 0
    fi
`
	writeFile(t, s.bin, strings.Replace(string(fake), `    if test "$3" = status;`, op+`    if test "$3" = status;`, 1))
	return body
}

func readUsage(t *testing.T, s sandbox, flag string) map[string]any {
	t.Helper()
	code, out, diag := s.run(context.Background(), s.home, []string{flag}, "")
	var record map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &record) != nil || strings.Contains(out+diag, "PRIVATE") || diag != "" || s.started() != "" {
		t.Fatalf("usage invoked Claude or exposed an unverified response %d %s", code, diag)
	}
	return record
}

func TestUsageOnlyReportsDefaultWindowsAndRefreshIsExplicit(t *testing.T) {
	s := newSandbox(t)
	now := time.Now().Unix()
	usageFixture(t, s, now)
	for _, flag := range []string{"--usage", "--refresh-usage"} {
		r := readUsage(t, s, flag)
		five, ok5 := r["fiveHour"].(map[string]any)
		week, ok7 := r["sevenDay"].(map[string]any)
		if !ok5 || !ok7 || r["status"] != "current" || five["used"] != float64(100) || week["used"] != float64(0) || week["reset"] != float64(now+86400) || five["observed"] != float64(now) {
			t.Fatal("invalid windows", r)
		}
		raw, _ := os.ReadFile(s.home + "/actions")
		if flag == "--usage" && len(raw) > 0 {
			t.Fatal("cache read refreshed an account")
		}
		var action fields
		if flag == "--refresh-usage" && (json.Unmarshal(raw, &action) != nil || len(action) != 2 || action.text("id") != "PRIVATE-02" || action.text("action") != "refresh") {
			t.Fatal("unexpected refresh")
		}
	}
}

func TestUsageHidesExpiredOrMalformedWindows(t *testing.T) {
	s := newSandbox(t)
	now := time.Now().Unix()
	body := usageFixture(t, s, now-3800)
	r := readUsage(t, s, "--usage")
	if r["status"] != "cached" || r["fiveHour"] != nil || r["sevenDay"] == nil {
		t.Fatal("old window became live", r)
	}
	for _, change := range []string{`"used_percentage":-1`, `"used_percentage":101`, `"missing":5`} {
		writeFile(t, s.home+"/roster", strings.Replace(body, `"used_percentage":0`, change, 1))
		r = readUsage(t, s, "--usage")
		if r["fiveHour"] != nil || r["sevenDay"] != nil || r["status"] != "unavailable" {
			t.Fatal("invalid percentage displayed", r)
		}
	}
}

func TestUsageFailureOrAccountChangeDoesNotClaimFreshData(t *testing.T) {
	s := newSandbox(t)
	body := usageFixture(t, s, time.Now().Unix())
	writeFile(t, s.home+"/failed", "")
	if readUsage(t, s, "--refresh-usage")["status"] != "cached" {
		t.Fatal("failed refresh reported success")
	}
	if err := os.Remove(s.home + "/failed"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.home+"/next", strings.Replace(body, `"default_account":"PRIVATE-02"`, `"default_account":"other"`, 1))
	if r := readUsage(t, s, "--refresh-usage"); r["status"] != "unavailable" || r["fiveHour"] != nil {
		t.Fatal("changed identity", r)
	}
	writeFile(t, s.home+"/roster", strings.Replace(body, `"usage_status":"reported"`, `"usage_status":"identity_changed"`, 1))
	if r := readUsage(t, s, "--usage"); r["fiveHour"] != nil || r["sevenDay"] != nil {
		t.Fatal("stale identity", r)
	}
}
