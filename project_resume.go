package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

// The SDK may request --resume even if every turn so far was handled by
// the bridge. Keep only empty, chat-specific hints in Orca's private scratch
// directory. Neither hint can restore a directory or grant file access.
type chatMarker string

type chatMarkers struct {
	local, detached chatMarker
}

func (t *team) chatMarkers(s snapshot, sid string) chatMarkers {
	dir := t.scratch
	if !sessionID.MatchString(sid) || !scratch.MatchString(dir) || filepath.Dir(dir) != filepath.Join(t.profile, "chat-scratch") {
		return chatMarkers{}
	}
	root, ok := realDir(dir)
	st, err := os.Lstat(dir)
	if !ok || root != dir || err != nil || !st.IsDir() || st.Mode().Perm() != 0700 || !ownEntry(st) {
		return chatMarkers{}
	}
	if _, err := s.authorized(dir); !errors.Is(err, errShare) {
		return chatMarkers{}
	}
	base := filepath.Join(dir, fmt.Sprintf(".orca-cage-%x", sha256.Sum256([]byte(t.id+"/"+sid))))
	return chatMarkers{chatMarker(base + ".local"), chatMarker(base + ".detached")}
}

func ownEntry(st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}

func (m chatMarker) exists() bool {
	if m == "" {
		return false
	}
	st, err := os.Lstat(string(m))
	return err == nil && st.Mode().IsRegular() && st.Mode().Perm() == 0600 && st.Size() == 0 && ownEntry(st)
}

func (m chatMarker) set() bool {
	if m == "" {
		return false
	}
	f, err := os.OpenFile(string(m), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		return f.Close() == nil
	}
	return errors.Is(err, os.ErrExist) && m.exists()
}

func (m chatMarkers) reconnect(v invocation) (invocation, bool) {
	at := slices.Index(v.args, "--resume")
	if at < 0 || slices.Contains(v.args, "--fork-session") {
		return v, false
	}
	if m.local.exists() {
		v.args = slices.Clone(v.args)
		v.args[at] = "--session-id"
	}
	return v, m.detached.exists()
}
