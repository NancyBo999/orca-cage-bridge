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
	"strings"
	"time"
)

var errProtocol = errors.New("Cage 内的 Claude 未完成模型和协作协议自检，请检查登录及应用版本。没有发送用户消息")
var cleanVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][a-zA-Z0-9.-]+)?$`)

func publicVersion(s string) string {
	s = strings.TrimSpace(s)
	if !cleanVersion.MatchString(s) {
		return "未知版本"
	}
	return s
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
func (b bridge) check(ctx context.Context, s snapshot) (int, error) {
	mode := "共享项目 · 允许在 Cage 授权范围内使用工具"
	_, err := s.authorized(b.dir)
	if err != nil && !errors.Is(err, errShare) {
		return 77, err
	}
	if err != nil {
		mode = "纯聊天 · 本机目录未共享。切到 Claude 后点底部「选择项目」或发送「选项目」可选择已共享目录"
	}
	dir, err := b.verify(ctx, s, err != nil)
	if err != nil {
		return 77, err
	}
	fmt.Fprintln(b.out, "Orca Cage Bridge", version, "· 当前检查目录为"+mode)
	if raw, err := b.capture(ctx, b.home, "version"); err == nil {
		fmt.Fprintln(b.out, "Cage", publicVersion(string(raw)), "· 网络检查、默认账号与挂载通过")
	}
	health, err := b.probe(ctx, dir)
	if err != nil {
		return 69, err
	}
	fmt.Fprintln(b.out, "Claude Code", health.claude, "· 模型选项", health.models, "· consult 和 report 已注册 · 没有发送用户消息")
	if b.orcaPath != "" {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(c, b.orcaPath, "--version")
		cmd.Dir = b.home
		cmd.Env = []string{"HOME=" + b.home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
		if value, err := cmd.Output(); err == nil {
			fmt.Fprintln(b.out, "Orca", publicVersion(string(value)), "· 请将 Claude 打开方式设为聊天，命令填入下方路径")
		} else {
			fmt.Fprintln(b.out, "未找到标准安装位置的 Orca CLI，跨模型协作暂不可用")
		}
	}
	fmt.Fprintln(b.out, b.home+"/.local/bin/orca-cage-claude")
	return 0, nil
}
