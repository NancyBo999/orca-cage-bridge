package main

import (
	"bytes"
	"debug/buildinfo"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const program = "orca-cage-claude"

var errInstaller = errors.New("安装未完成。请检查目录权限、下载包、原程序及备份，安装器不会覆盖无关文件或软链接")
var errRollback = errors.New("没有可用的上一版。请先安装新版本或从可信的本地备份恢复")

// A build ID and ad-hoc macOS signature guard against accidental overwrites
// and damaged bundles. They are not publisher authentication.
func bridgeBytes(path string) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 64<<20 {
		return nil, errInstaller
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil || info.Path != "orca-cage-bridge" {
		return nil, errInstaller
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errInstaller
	}
	return data, nil
}
func stageBinary(dir string, body []byte) (string, error) {
	f, err := os.CreateTemp(dir, ".orca-cage-stage-*")
	if err != nil {
		return "", errInstaller
	}
	name := f.Name()
	_, err = f.Write(body)
	if err == nil {
		err = f.Chmod(0700)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && runtime.GOOS == "darwin" {
		check := exec.Command("/usr/bin/codesign", "--verify", "--strict", "--all-architectures", name)
		check.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
		err = check.Run()
	}
	if err != nil {
		os.Remove(name)
		return "", errInstaller
	}
	return name, nil
}

// The previous binary and the executable always live on the destination
// filesystem. A failed preparation cannot truncate a running provider.
func installBinary(home, source string, rollback bool) (string, error) {
	dir := filepath.Join(home, ".local/bin")
	dest := filepath.Join(dir, program)
	backup := filepath.Join(dir, "."+program+".previous")
	if rollback {
		source = backup
	}
	body, err := bridgeBytes(source)
	if err != nil {
		if rollback && os.IsNotExist(err) {
			return "", errRollback
		}
		return "", errInstaller
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", errInstaller
	}
	old, err := bridgeBytes(dest)
	if err != nil && !os.IsNotExist(err) {
		return "", errInstaller
	}
	if _, err := bridgeBytes(backup); err != nil && !os.IsNotExist(err) {
		return "", errInstaller
	}
	next, err := stageBinary(dir, body)
	if err != nil {
		return "", err
	}
	defer os.Remove(next)
	if len(old) > 0 && !bytes.Equal(old, body) {
		copy, err := stageBinary(dir, old)
		if err != nil {
			return "", err
		}
		defer os.Remove(copy)
		if os.Rename(copy, backup) != nil {
			return "", errInstaller
		}
	}
	if err := os.Rename(next, dest); err != nil {
		return "", errInstaller
	}
	return dest, nil
}
func (b bridge) install(rollback bool) (int, error) {
	source, err := os.Executable()
	if err != nil {
		return 78, errInstaller
	}
	dest, err := installBinary(b.home, source, rollback)
	if err != nil {
		return 78, err
	}
	if rollback {
		fmt.Fprintln(b.out, "已恢复上一版。")
	} else {
		fmt.Fprintln(b.out, "已安装 Orca Cage Bridge", version)
	}
	fmt.Fprintln(b.out, "新开的 Claude 聊天使用下方路径，正在运行的会话保持不变。")
	fmt.Fprintln(b.out, dest)
	return 0, nil
}
