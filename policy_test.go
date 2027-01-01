package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = `{"protocol":1,"status":"completed","config_path":"/c/config.json","version":"0.2.9","data":{
"ready":true,"network_open":true,"network_paused":false,"vm_running":true,"workspace":"/work",
"projects":["/work"],"project_groups":[{"workspace":"/work","folders":["/work"]}],
"safety":{"gate":{"mode":"open","fault":false,"policy_verified":true,"run_id":"fixture-run"},"report":{"run_id":"fixture-run","checks":[
{"id":"egress_policy","state":"passed","critical":true},
{"id":"proxy_transport","state":"passed","critical":true},
{"id":"dns_transport","state":"passed","critical":true},
{"id":"guest_settings","state":"passed","critical":true},
{"id":"browser_settings","state":"passed","critical":true},
{"id":"filesystem_boundary","state":"passed","critical":true},
{"id":"management_boundary","state":"passed","critical":true},
{"id":"fail_closed","state":"passed","critical":true},
{"id":"udp_policy","state":"passed","critical":true},
{"id":"ipv6_policy","state":"passed","critical":true},
{"id":"exit_consistency","state":"passed","critical":true},
{"id":"third_party_reputation","state":"unknown","critical":false}
]}}}}`
const roster = `{"protocol":1,"status":"completed","config_path":"/c/config.json","data":{"default_account":"a",
"accounts":[{"id":"b","enabled":true,"status":"signed_out"},{"id":"a","enabled":true,"status":"ready"}]}}`

func TestReadyRequiresLocalVerifiedCage(t *testing.T) {
	s, err := readStatus([]byte(good), "/c/config.json")
	if err != nil || s.Workspace != "/work" {
		t.Fatalf("ready cage rejected: %v", err)
	}
	for _, tc := range [][2]string{
		{`"ready":true`, `"ready":false`},
		{"completed", "failed"}, {"vm_running", "missing"}, {"network_open", "unknown"},
		{"network_paused", "missing"}, {"fault", "unknown"}, {"policy_verified", "missing"},
		{"open\",", "locked\","}, {"egress_policy", "new"}, {"critical\":true", "critical\":false"},
		{"passed", "failed"}, {"protocol\":1", "protocol\":2"}, {"/c/config.json", "/different"},
		{"third_party_reputation", "other"}, {"critical\":false", "critical\":true"},
	} {
		if tc[0] == "third_party_reputation" {
			continue
		}
		input := strings.Replace(good, tc[0], tc[1], 1)
		if input == good {
			t.Fatal("bad fixture", tc)
		}
		if _, err := readStatus([]byte(input), "/c/config.json"); err == nil {
			t.Errorf("allowed invalid %v", tc)
		}
	}
	for _, input := range []string{"", good + "{}", `{"secret":"redaction-mark"}`} {
		if _, err := readStatus([]byte(input), "/c/config.json"); err == nil || strings.Contains(err.Error(), "redaction-mark") {
			t.Error("malformed status was accepted or reflected")
		}
	}
}
func TestSafetyReportRequiresMatchingNonemptyRun(t *testing.T) {
	for _, input := range []string{
		strings.ReplaceAll(good, `"run_id":"fixture-run"`, `"run_id":""`),
		strings.ReplaceAll(good, `"run_id":"fixture-run"`, `"run_removed":true`),
		strings.Replace(good, "fixture-run", "other-run", 1),
	} {
		if _, err := readStatus([]byte(input), "/c/config.json"); err == nil {
			t.Error("accepted a network report with missing or stale run IDs")
		}
	}
}
func TestNoAccountSwitchWhenDefaultUnavailable(t *testing.T) {
	if err := checkAccount([]byte(roster), "/c/config.json"); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{"ready", "signed_out"}, {"true", "false"}, {"default_account", "x"}, {"/c/config.json", "/x"}, {"completed", "pending"}} {
		input := strings.ReplaceAll(roster, change[0], change[1])
		if err := checkAccount([]byte(input), "/c/config.json"); err == nil {
			t.Errorf("accepted %v", change)
		}
	}
}

func TestPathBoundaryAndGroupMembership(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	dir := filepath.Join(top, "demo 中文")
	extra := filepath.Join(top, "second")
	outside := dir + "-prod"
	nested := filepath.Join(dir, "a b")
	for _, p := range []string{dir, nested, extra, outside} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extra, filepath.Join(dir, "to-second")); err != nil {
		t.Fatal(err)
	}
	s, err := readStatus([]byte(strings.ReplaceAll(good, "/work", dir)), "/c/config.json")
	if err != nil {
		t.Fatal(err)
	}
	// A stale projects entry without an active group must not activate automatic sharing.
	s.Projects = append(s.Projects, extra)
	for _, p := range []string{dir, nested} {
		if got, err := s.authorized(p); err != nil || got != p {
			t.Errorf("denied %q: %v", p, err)
		}
	}
	for _, p := range []string{dir + "-prod", top, extra, filepath.Join(dir, "escape"), filepath.Join(dir, "to-second"), filepath.Join(dir, "missing"), "/", "."} {
		if _, err := s.authorized(p); err == nil {
			t.Errorf("unauthorized %q", p)
		}
	}
	if err := os.WriteFile(filepath.Join(nested, ".git"), []byte("gitdir: "+outside+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorized(nested); err == nil {
		t.Error("worktree with external gitdir accepted")
	}
	if err := os.WriteFile(filepath.Join(nested, ".git"), []byte("gitdir: ../.git/worktrees/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git/worktrees/demo"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorized(nested); err != nil {
		t.Errorf("internal gitdir denied: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git/worktrees/demo/commondir"), []byte(outside+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.authorized(nested); err == nil {
		t.Error("external git commondir accepted")
	}
}
