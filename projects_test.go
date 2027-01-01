package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestStandaloneProjectQueryInvokesOnlyLocalInventory(t *testing.T) {
	s := newSandbox(t)
	var out, diag bytes.Buffer
	const query = `#!/bin/sh
set -eu
test "$*" = "worktree ps --environment local --limit 1000 --json" || exit 42
test -z "${ORCA_PAIRING_CODE:-}" || exit 43
printf '{"ok":true,"result":{"truncated":true,"worktrees":[{"path":"%s/project with spaces","address":{"environment":"local","worktree":"id:example"},"title":"PRIVATE"}]}}\n' "$HOME"
`
	t.Setenv("ORCA_PAIRING_CODE", "PRIVATE")
	b := bridge{home: s.home, dir: s.home, orcaPath: filepath.Join(s.home, "orca"), timeout: time.Second, out: &out, diagnostic: &diag}
	writeFile(t, b.orcaPath, query)
	if code := b.run(context.Background(), []string{"--projects"}); code != 0 || !strings.Contains(out.String(), s.dir) || !strings.Contains(out.String(), "部分工作区") || strings.Contains(out.String(), "PRIVATE") || s.started() != "" {
		t.Errorf("unexpected inventory %d %q %q", code, out.String(), diag.String())
	}
	for _, broken := range []string{"echo PRIVATE", "echo PRIVATE >&2; exit 2"} {
		out.Reset()
		diag.Reset()
		writeFile(t, b.orcaPath, "#!/bin/sh\n"+broken+"\n")
		if code := b.run(context.Background(), []string{"--projects"}); code != 69 || out.Len() != 0 || strings.Contains(diag.String(), "PRIVATE") {
			t.Errorf("unsafe lookup failure %d", code)
		}
	}
}

func TestOrcaProjectListIsLocalAndShared(t *testing.T) {
	sb := newSandbox(t)
	raw, err := os.ReadFile(filepath.Join(sb.home, "ready"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := readStatus(raw, sb.home+"/.claude-cage/config.json")
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(sb.dir, "sub")
	remote := filepath.Join(sb.dir, "remote")
	link := filepath.Join(sb.dir, "escape")
	externalGit := filepath.Join(sb.dir, "externalgit")
	for _, p := range []string{nested, remote, externalGit} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, externalGit+"/.git", "gitdir: "+sb.home+"\n")
	if err = os.Symlink(sb.home, link); err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{}
	for _, p := range []string{sb.home, nested, remote, sb.dir, link, externalGit, sb.dir} {
		env := "local"
		if p == remote {
			env = "another-machine"
		}
		rows = append(rows, map[string]any{"path": p, "address": map[string]string{"environment": env, "worktree": "opaque-id"}, "agent": "PRIVATE"})
	}
	body, _ := json.Marshal(map[string]any{"ok": true, "result": map[string]any{"worktrees": rows, "truncated": true}})
	if request, err := parseLaunch([]string{"--projects"}); err != nil || request.kind != "--projects" {
		t.Error("no projects command")
	}
	matches, truncated, err := projectMatches(s, body)
	if err != nil || !truncated || !reflect.DeepEqual(matches, []string{sb.dir, nested}) {
		t.Fatalf("unsafe workspace list %#v: %v", matches, err)
	}
	for _, bad := range []string{"bad-json", `{"ok":false,"error":{"message":"PRIVATE"}}`, `{"ok":true,"result":{}}`} {
		if _, _, err := projectMatches(s, []byte(bad)); err == nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Error("did not safely report unavailable app")
		}
	}
	if got, _, err := projectMatches(s, []byte(`{"ok":true,"result":{"worktrees":[]}}`)); err != nil || len(got) > 0 {
		t.Error("empty folder list was not supported")
	}
}
