package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var errProtocol = errors.New("Cage 内的 Claude 未完成模型和协作协议自检，请检查登录及应用版本。没有发送用户消息")
var cleanVersion = regexp.MustCompile(`^([0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5})([-+][a-zA-Z0-9.-]+)?$`)

func publicVersion(s string) string {
	if parts := cleanVersion.FindStringSubmatch(strings.TrimSpace(s)); parts != nil {
		return parts[1]
	}
	return "unknown"
}

type health struct {
	claude string
	models int
}

// Walk the same stdio path used by Orca, including the guest SDK MCP
// handshake. This diagnostic has no session authority or prompt source.
func (b bridge) probe(ctx context.Context, dir string) (health, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	input, send := io.Pipe()
	read, output := io.Pipe()
	b.in = input
	b.out = output
	b.team = &team{}
	args := []string{"--print", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--permission-prompt-tool", "stdio"}
	v := invocation{kind: "chat", args: args}.chatOnly()
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { input.Close(); read.Close() })
	go func() {
		defer close(done)
		defer output.Close()
		defer input.Close()
		_, _ = b.relay(ctx, dir, v)
	}()
	defer func() { send.Close(); read.Close(); cancel(); <-done; stop() }()
	scanner := bufio.NewScanner(read)
	scanner.Buffer(make([]byte, 65536), maxFrame)
	n := 0
	rpc := func(subtype string, target any) bool {
		n++
		id := fmt.Sprintf("check-%d", n)
		line, _ := json.Marshal(map[string]any{"type": "control_request", "request_id": id, "request": map[string]string{"subtype": subtype}})
		if _, err := send.Write(append(line, '\n')); err != nil {
			return false
		}
		for scanner.Scan() {
			var frame struct {
				Type     string
				Response struct {
					ID       string `json:"request_id"`
					Subtype  string
					Response json.RawMessage
				}
			}
			if json.Unmarshal(scanner.Bytes(), &frame) != nil {
				return false
			}
			if frame.Type == "control_response" && frame.Response.ID == id {
				return frame.Response.Subtype == "success" && json.Unmarshal(frame.Response.Response, target) == nil
			}
		}
		return false
	}
	var hello struct {
		Version string `json:"claude_code_version"`
		Account struct{ Email string }
	}
	var catalog struct{ Models []json.RawMessage }
	if !rpc("initialize", &hello) || hello.Account.Email == "" || !rpc("list_models", &catalog) || len(catalog.Models) == 0 {
		return health{}, errProtocol
	}
	// MCP initializes asynchronously. Poll only this read-only control, not
	// model generation. Stop on a connected server with an incompatible API.
	for i := 0; i < 24; i++ {
		var status struct {
			McpServers []struct {
				Name, Status string
				Tools        []struct{ Name string }
			}
		}
		if !rpc("mcp_status", &status) {
			return health{}, errProtocol
		}
		for _, server := range status.McpServers {
			if server.Name != teamServer || server.Status != "connected" {
				continue
			}
			tools := map[string]bool{}
			for _, t := range server.Tools {
				tools[t.Name] = true
			}
			if !tools["consult"] || !tools["report"] {
				return health{}, errProtocol
			}
			return health{publicVersion(hello.Version), len(catalog.Models)}, nil
		}
		select {
		case <-ctx.Done():
			return health{}, errProtocol
		case <-time.After(120 * time.Millisecond):
		}
	}
	return health{}, errProtocol
}

// This deliberately small allowlist is also the public issue report. Do not
// serialize an SDK response, a snapshot, the environment or an error string.
type supportReport struct {
	Schema int    `json:"schema"`
	Bridge string `json:"bridge"`
	Arch   string `json:"arch"`
	Mode   string `json:"mode"`
	Cage   string `json:"cage"`
	Orca   string `json:"orca"`
	Claude string `json:"claude_code"`
	Models int    `json:"models"`
	Status string `json:"status"`
	Exit   int    `json:"exit_code"`
}

func supportStatus(err error) string {
	switch err {
	case nil:
		return "ok"
	case errInstall:
		return "setup"
	case errProbe:
		return "cage-unavailable"
	case errReport:
		return "cage-status"
	case errGate:
		return "network-or-vm"
	case errAccount:
		return "account"
	case errDirectory, errShare:
		return "mount"
	case errGit:
		return "git"
	case errProtocol:
		return "protocol"
	default:
		return "unknown"
	}
}

func (b bridge) collectHealth(ctx context.Context, r *supportReport) (int, error) {
	if b.orcaPath != "" {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(c, b.orcaPath, "--version")
		cmd.Dir = b.home
		cmd.Env = []string{"HOME=" + b.home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
		if value, err := cmd.Output(); err == nil {
			r.Orca = publicVersion(string(value))
		}
	}
	s, code, err := b.preflight(ctx)
	if err != nil {
		return code, err
	}
	if raw, err := b.capture(ctx, b.home, "version"); err == nil {
		r.Cage = publicVersion(string(raw))
	}
	_, err = s.authorized(b.dir)
	if errors.Is(err, errGit) {
		b.fileView = true
		_, err = s.fileDirectory(b.dir)
	}
	if err != nil && !errors.Is(err, errShare) {
		return 77, err
	}
	limited := err != nil
	dir, err := b.verify(ctx, s, limited)
	if err != nil {
		return 77, err
	}
	r.Mode = "shared"
	if limited {
		r.Mode = "chat-only"
	} else if b.fileView {
		r.Mode = "workspace-files"
	}
	health, err := b.probe(ctx, dir)
	if err != nil {
		return 69, err
	}
	r.Claude, r.Models = health.claude, health.models
	return 0, nil
}

func (b bridge) check(ctx context.Context, support bool) (int, error) {
	r := supportReport{Schema: 1, Bridge: publicVersion(version), Arch: runtime.GOARCH,
		Mode: "unknown", Cage: "unknown", Claude: "unknown", Orca: "unknown"}
	code, err := b.collectHealth(ctx, &r)
	if support {
		r.Status, r.Exit = supportStatus(err), code
		if json.NewEncoder(b.out).Encode(r) != nil {
			return 74, errors.New("无法写入诊断报告")
		}
		return code, nil
	}
	if err != nil {
		return code, err
	}
	mode := "共享项目 · 允许在 Cage 授权范围内使用工具"
	if r.Mode == "chat-only" {
		mode = "纯聊天 · 本机目录未共享。首次发任务时可确认共享当前项目，临时换目录才需「选择项目」"
	} else if r.Mode == "workspace-files" {
		mode = "当前 Orca 工作树 · 文件已共享，Git 和命令留在 Mac"
	}
	fmt.Fprintln(b.out, "Orca Cage Bridge", r.Bridge, "· 当前检查目录为"+mode)
	fmt.Fprintln(b.out, "Cage", r.Cage, "· 网络检查、默认账号与挂载通过")
	fmt.Fprintln(b.out, "Claude Code", r.Claude, "· 模型选项", r.Models, "· consult 和 report 已注册 · 没有发送用户消息")
	if r.Orca == "unknown" {
		fmt.Fprintln(b.out, "未能确认标准位置的 Orca CLI 版本，请检查应用安装与跨模型协作")
	} else {
		fmt.Fprintln(b.out, "Orca", r.Orca, "· 请将 Claude 打开方式设为聊天，命令填入下方路径")
	}
	fmt.Fprintln(b.out, b.home+"/.local/bin/orca-cage-claude")
	return 0, nil
}
