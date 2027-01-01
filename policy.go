package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Parse only fields used for decisions. Never reflect an agent payload in an error.
type reply[T any] struct {
	Protocol int
	Status   string
	Config   string `json:"config_path"`
	Version  string
	Data     T
}
type projectGroup struct {
	Workspace string
	Folders   []string
}
type snapshot struct {
	Ready          bool
	VM             bool   `json:"vm_running"`
	Open           bool   `json:"network_open"`
	Paused         *bool  `json:"network_paused"`
	Update         bool   `json:"environment_update_required"`
	StorageMissing bool   `json:"storage_missing"`
	NetworkError   string `json:"network_error"`
	ProjectError   string `json:"project_error"`
	Workspace      string
	Projects       []string
	Groups         []projectGroup `json:"project_groups"`
	Safety         struct {
		Gate struct {
			Mode     string
			Fault    *bool
			Verified bool   `json:"policy_verified"`
			Run      string `json:"run_id"`
		}
		Report struct {
			Run    string `json:"run_id"`
			Checks []struct {
				ID, State string
				Critical  bool
			}
		}
	}
}
type accounts struct {
	Default  string `json:"default_account"`
	Accounts []struct {
		ID, Status string
		Enabled    bool
	}
}

var (
	errReport  = errors.New("无法确认本机 Cage 的状态，请确认 Cage 已启动并使用默认配置")
	errGate    = errors.New("Cage 虚拟机或网络安全检查未通过，请在 Cage 中确认环境和网络状态")
	errAccount = errors.New("Cage 的默认 Claude 账号未就绪，请在 Cage 内检查登录及默认账号")
	errShare   = errors.New("当前工作目录不在 Cage 已共享的项目内，请在 Orca 打开已共享的目录，或先在 Cage 手动添加该项目")
	errGit     = errors.New("Git 工作树依赖共享范围外或不可读的元数据，请使用独立克隆或核对 Cage 已授权的项目目录")
)

func parseReply[T any](raw []byte, config string) (T, error) {
	var msg reply[T]
	if json.Unmarshal(raw, &msg) != nil || msg.Protocol != 1 || msg.Status != "completed" || msg.Config != config || config == "" {
		var zero T
		return zero, errReport
	}
	return msg.Data, nil
}
func readStatus(raw []byte, config string) (snapshot, error) {
	s, err := parseReply[snapshot](raw, config)
	if err != nil {
		return snapshot{}, err
	}
	g, r := s.Safety.Gate, s.Safety.Report
	if !s.Ready || !s.VM || !s.Open || s.Paused == nil || *s.Paused || s.Update || s.StorageMissing || s.NetworkError != "" || s.ProjectError != "" ||
		g.Mode != "open" || g.Fault == nil || *g.Fault || !g.Verified || strings.TrimSpace(g.Run) == "" || g.Run != r.Run {
		return snapshot{}, errGate
	}
	// Require the 0.2.9 isolation checks and fail on any newly added critical failure.
	required := map[string]bool{"egress_policy": true, "proxy_transport": true, "dns_transport": true,
		"guest_settings": true, "browser_settings": true, "filesystem_boundary": true, "management_boundary": true,
		"fail_closed": true, "udp_policy": true, "ipv6_policy": true, "exit_consistency": true}
	for _, c := range r.Checks {
		if c.Critical && c.State != "passed" {
			return snapshot{}, errGate
		}
		if c.Critical {
			delete(required, c.ID)
		}
	}
	if len(required) > 0 {
		return snapshot{}, errGate
	}
	return s, nil
}
func checkAccount(raw []byte, config string) error {
	r, err := parseReply[accounts](raw, config)
	if err != nil {
		return err
	}
	for _, a := range r.Accounts {
		if r.Default != "" && a.ID == r.Default && a.Enabled && a.Status == "ready" {
			return nil
		}
	}
	return errAccount
}

// Match real directories by component. A retargeted symlink in an old entry is
// not permission for a different directory. Require the live project group too:
// Cage's "claude" subcommand can persist an unrecognized directory as a new share.
func realDir(p string) (string, bool) {
	if !filepath.IsAbs(p) || strings.ContainsAny(p, "\r\n") {
		return "", false
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil || real == "/" {
		return "", false
	}
	st, err := os.Stat(real)
	return real, err == nil && st.IsDir()
}
func inside(root, path string) bool {
	return root == path || (root != "" && strings.HasPrefix(path, root+"/"))
}
func (s snapshot) authorized(dir string) (string, error) {
	real, ok := realDir(dir)
	if !ok {
		return "", errShare
	}
	for _, g := range s.Groups {
		if !slices.Contains(s.Projects, g.Workspace) {
			continue
		}
		for _, root := range g.Folders {
			if !inside(root, real) {
				continue
			}
			if canonical, valid := realDir(root); !valid || canonical != root {
				continue
			}
			if !gitOK(real, root, g.Folders) {
				return "", errGit
			}
			return real, nil
		}
	}
	return "", errShare
}

func metadataFile(p string) (string, bool) {
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return "", false
	}
	f, err := os.Open(p)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 8193))
	value := strings.TrimSpace(string(b))
	return value, err == nil && len(b) <= 8192 && value != "" && !strings.ContainsAny(value, "\r\n")
}
func sharedTarget(base, p string, roots []string) (string, bool) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	target, ok := realDir(p)
	if !ok {
		return "", false
	}
	for _, r := range roots {
		if resolved, ok := realDir(r); ok && resolved == r && inside(r, target) {
			return target, true
		}
	}
	return "", false
}

// Follow gitdir and commondir as data only; never run repository code or git.
func gitOK(dir, root string, roots []string) bool {
	for p := dir; inside(root, p); p = filepath.Dir(p) {
		path := filepath.Join(p, ".git")
		st, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false
		}
		if !st.IsDir() {
			line, ok := metadataFile(path)
			if !ok || !strings.HasPrefix(line, "gitdir: ") {
				return false
			}
			path = strings.TrimSpace(strings.TrimPrefix(line, "gitdir: "))
			if path == "" {
				return false
			}
		}
		gd, ok := sharedTarget(p, path, roots)
		if !ok {
			return false
		}
		common := filepath.Join(gd, "commondir")
		if _, err := os.Lstat(common); os.IsNotExist(err) {
			return true
		}
		c, ok := metadataFile(common)
		if !ok {
			return false
		}
		_, ok = sharedTarget(gd, c, roots)
		return ok
	}
	return true
}
