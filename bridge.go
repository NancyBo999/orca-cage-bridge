package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var version = "1.4.0"

type bridge struct {
	home, dir       string
	orcaPath        string // diagnostic CLI only, never taken from the caller
	in              io.Reader
	out, diagnostic io.Writer
	timeout, poll   time.Duration
	team            *team
	choose          projectChooser
}

var (
	errInstall   = errors.New("未检测到本机 Cage 应用或默认配置，请在 Cage 内完成设置")
	errProbe     = errors.New("Cage 未响应，请检查应用和虚拟机，桥接不会启动 Mac Claude")
	errDirectory = errors.New("Cage 未挂载相同的工作目录，已取消启动")
	errGuest     = errors.New("Cage 内的 Claude 进程退出异常，请在 Cage 内检查账号、版本和项目状态")
)

func (b bridge) binary() string {
	return filepath.Join(b.home, "Applications/Cage.app/Contents/Resources/cage")
}
func (b bridge) config() string { return filepath.Join(b.home, ".claude-cage/config.json") }

func (b bridge) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, b.binary(), args...)
	c.Dir = dir
	// Do not inherit Orca's login shell, agent tokens, proxy variables, SSH
	// agent, alternate Cage configuration or user's PATH (which may contain Claude).
	c.Env = []string{"HOME=" + b.home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = time.Second
	return c
}
func (b bridge) capture(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	cmd := b.command(ctx, dir, args...)
	// stdin is /dev/null and stderr is discarded, never mixed into SDK stdout.
	var result bytes.Buffer
	cmd.Stdout = &result
	if err := cmd.Run(); err != nil {
		return nil, errProbe
	}
	return result.Bytes(), nil
}
func (b bridge) agent(ctx context.Context, method string) ([]byte, error) {
	return b.capture(ctx, b.home, "agent", "call", method, "--scope", "local", "--config", b.config())
}
func (b bridge) status(ctx context.Context) (snapshot, error) {
	raw, err := b.agent(ctx, "status")
	if err != nil {
		return snapshot{}, err
	}
	return readStatus(raw, b.config())
}
func (b bridge) stillShared(ctx context.Context, dir string) error {
	s, err := b.status(ctx)
	if err != nil {
		return err
	}
	now, err := s.authorized(dir)
	if err != nil {
		return err
	}
	if now != dir {
		return errDirectory
	}
	return nil
}
func (b bridge) verify(ctx context.Context, s snapshot, catalog bool) (string, error) {
	dir := b.dir
	if catalog {
		dir = s.Workspace
	}
	dir, err := s.authorized(dir)
	if err != nil {
		return "", err
	}
	raw, err := b.agent(ctx, "claude-accounts.get")
	if err != nil {
		return "", err
	}
	if err = checkAccount(raw, b.config()); err != nil {
		return "", err
	}
	pwd, err := b.capture(ctx, dir, "run", "--here", "pwd")
	if err != nil || strings.TrimSuffix(string(pwd), "\n") != dir {
		return "", errDirectory
	}
	// Re-check right before "cage claude", which would otherwise auto-share an
	// unrecognized directory. This is a preflight, not an atomic Cage API.
	return dir, b.stillShared(ctx, dir)
}
func (b bridge) run(ctx context.Context, args []string) int {
	code, err := b.start(ctx, args)
	if err != nil {
		fmt.Fprintln(b.diagnostic, "[Orca → Cage]", err)
	}
	return code
}

func (b bridge) preflight(ctx context.Context) (snapshot, int, error) {
	for _, name := range []string{b.binary(), b.config()} {
		st, err := os.Lstat(name)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0022 != 0 {
			return snapshot{}, 78, errInstall
		}
	}
	s, err := b.status(ctx)
	if err != nil {
		return snapshot{}, 69, err
	}
	return s, 0, nil
}

func (b bridge) start(ctx context.Context, args []string) (int, error) {
	launch, err := parseLaunch(args)
	if err != nil {
		return 64, err
	}
	if launch.kind == "--bridge-version" {
		fmt.Fprintln(b.out, "orca-cage-claude", version)
		return 0, nil
	}
	if launch.kind == "--install" || launch.kind == "--rollback" {
		return b.install(launch.kind == "--rollback")
	}
	if launch.kind == "--check" || launch.kind == "--support" {
		return b.check(ctx, launch.kind == "--support")
	}
	s, code, err := b.preflight(ctx)
	if err != nil {
		return code, err
	}
	if launch.kind == "--projects" {
		if err := b.projects(ctx, s); err != nil {
			return 69, err
		}
		return 0, nil
	}
	if launch.kind == "info" {
		// Even help and version run inside an existing mount. Never rely
		// on a particular Cage release bypassing auto-share for those flags.
		dir, err := b.verify(ctx, s, true)
		if err != nil {
			return 77, err
		}
		data, err := b.capture(ctx, dir, "claude", launch.args[0])
		if err != nil {
			return 69, err
		}
		if _, err = b.out.Write(data); err != nil {
			return 74, errGuest
		}
		return 0, nil
	}
	base := launch
	var marks chatMarkers
	if launch.kind == "chat" && b.team != nil && launch.nativeSession() {
		marks = b.team.chatMarkers(s, launch.session)
		var detached bool
		base, detached = marks.reconnect(launch)
		launch = base
		if detached {
			launch = base.relaunch(false, false)
		} else if _, err := s.authorized(b.dir); errors.Is(err, errShare) {
			// Never let Cage's implicit project sharing see this directory.
			// Use an already mounted workspace with all file tools disabled.
			launch = launch.chatOnly()
		}
	} else {
		b.team = nil
	}
	dir, err := b.verify(ctx, s, launch.kind == "catalog" || launch.kind == "chat-only")
	if err != nil {
		return 77, err
	}
	if launch.kind == "--doctor" {
		fmt.Fprintln(b.out, "Orca → Cage", version, "· 虚拟机与网络检查通过 · 默认账号就绪 · 当前目录已在虚拟机挂载")
		return 0, nil
	}
	if b.team != nil && base.session != "" && base.nativeSession() {
		return b.projectChat(ctx, dir, launch, base, marks)
	}
	return b.relay(ctx, dir, launch)
}

func (b bridge) relay(parent context.Context, dir string, launch invocation) (int, error) {
	return b.relayOnce(parent, dir, launch, nil)
}

func (b bridge) relayOnce(parent context.Context, dir string, launch invocation, project *projectSession) (int, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	cmd := b.command(ctx, dir, append([]string{"claude"}, launch.args...)...)
	sdk := &frameWriter{dst: b.out}
	defer sdk.close()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return 74, errGuest
	}
	wire := &sessionWire{ctx: ctx, sdk: sdk, guest: &frameWriter{dst: stdin}, team: b.team, limited: launch.kind == "chat-only", session: launch.session, dir: dir}
	if project != nil {
		wire.controls = &project.controls
		wire.selected = project.selected != nil
	}
	if b.team != nil && launch.nativeSession() && launch.progressSession != "" {
		wire.progress = &thinkingProgress{session: launch.progressSession, limited: wire.limited}
		if wire.selected {
			wire.progress.project = dir
		}
	}
	stdout := &frameOutput{emit: wire.receive}
	cmd.Stdout = stdout
	defer func() { cancel(); wire.wait(); wire.guest.close() }()
	if err = cmd.Start(); err != nil {
		stdin.Close()
		return 69, errGuest
	}

	// Keep the input reader independent of child exit. Replies to local
	// controls share the guest output stream, one complete frame at a time.
	input := make(chan error, 1)
	done := make(chan error, 1)
	go func() {
		var err error
		if project != nil {
			err = project.stream(wire)
		} else {
			err = forwardInput(b.in, launch.kind == "catalog", wire)
		}
		input <- err
		stdin.Close()
	}()
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(b.poll)
	defer ticker.Stop()
	stop := func(code int, cause error) (int, error) {
		cancel()
		<-done
		return code, cause
	}
	for {
		select {
		case <-parent.Done():
			return stop(130, nil)
		case err := <-input:
			if errors.Is(err, errRotate) {
				// Drain the old process so Claude can commit the prior turn.
				select {
				case old := <-done:
					if old != nil || len(stdout.tail) != 0 {
						return 74, errGuest
					}
					return 0, errRotate
				case <-parent.Done():
					return stop(130, nil)
				case <-time.After(5 * time.Second):
					return stop(74, errRestore)
				}
			}
			if errors.Is(err, errPickChanged) || errors.Is(err, errRestore) {
				return stop(77, err)
			}
			if errors.Is(err, errInbound) {
				return stop(77, errInbound)
			}
			if errors.Is(err, errFrame) {
				return stop(65, errFrame)
			}
			input = nil
		case err := <-done:
			if parent.Err() != nil {
				return 130, nil
			}
			if err == nil {
				if len(stdout.tail) != 0 {
					return 74, errGuest
				}
				select {
				case cause := <-input:
					if errors.Is(cause, errRotate) {
						return 0, errRotate
					}
					if errors.Is(cause, errPickChanged) || errors.Is(cause, errRestore) {
						return 77, cause
					}
					if errors.Is(cause, errInbound) {
						return 77, errInbound
					}
					if errors.Is(cause, errFrame) {
						return 65, errFrame
					}
				default:
				}
				return 0, nil
			}
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() > 0 {
				return exit.ExitCode(), errGuest
			}
			return 70, errGuest
		case <-ticker.C:
			if err := b.stillShared(ctx, dir); err != nil {
				return stop(77, err)
			}
		}
	}
}
