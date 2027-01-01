// Command orca-cage-claude is a local, stdio-only adapter for Orca Chat on macOS.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"syscall"
	"time"
)

// Resolve the account from the OS, not HOME injected by the project shell.
func accountHome() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}
func main() {
	home, err := accountHome()
	if err != nil || home == "" || home == "/" {
		fmt.Fprintln(os.Stderr, "[Orca → Cage] 无法识别本机用户")
		os.Exit(78)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[Orca → Cage] 当前目录不可用")
		os.Exit(72)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	b := bridge{home: home, choose: showProjectDialog, dir: cwd, orcaPath: orcaCLI, in: os.Stdin, out: os.Stdout, diagnostic: os.Stderr, timeout: 8 * time.Second, poll: 10 * time.Second}
	b.team = localTeam(home, cwd, os.Getenv)
	code := b.run(ctx, os.Args[1:])
	cancel()
	os.Exit(code)
}
