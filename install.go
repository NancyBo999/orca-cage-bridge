package main

import (
	"bytes"
	"debug/buildinfo"
	"debug/macho"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

const program = "orca-cage-claude"

var errInstaller = errors.New("安装未完成。请检查目录写入权限和剩余空间")
var errSource = errors.New("无法核对安装程序的构建信息或架构，请重新取得可信的完整安装包")
var errSignature = errors.New("程序签名校验失败，请检查安装包和已有程序的完整性")
var errDestination = errors.New("请检查 ~/.local 和 ~/.local/bin，二者必须是本人拥有且其他用户不可写的目录，不支持软链接")
var errExisting = errors.New("原程序或备份不是可识别的桥接文件，请先手动核对。不会覆盖无关文件或软链接")
var errBusy = errors.New("无法独占安装目录。如正在安装或恢复，请等它结束再试")
var errRollback = errors.New("没有可用的上一版。请先安装新版本或从可信的本地备份恢复")

func bridgeImage(r io.ReaderAt) bool {
	info, err := buildinfo.Read(r)
	return err == nil && info.Path == "orca-cage-bridge"
}

// buildinfo.Read on a universal Mach-O checks the first architecture only.
// Verify the exact bytes we stage, including the other CPU's executable.
func validBridge(data []byte) bool {
	r := bytes.NewReader(data)
	if runtime.GOOS != "darwin" {
		return bridgeImage(r)
	}
	fat, err := macho.NewFatFile(r)
	if errors.Is(err, macho.ErrNotFat) {
		return bridgeImage(r)
	}
	if err != nil || len(fat.Arches) != 2 {
		return false
	}
	seen := map[macho.Cpu]bool{}
	for _, arch := range fat.Arches {
		cpu := arch.FatArchHeader.Cpu
		if seen[cpu] || (cpu != macho.CpuAmd64 && cpu != macho.CpuArm64) ||
			arch.File.Cpu != cpu || arch.Type != macho.TypeExec ||
			int64(arch.Offset)+int64(arch.Size) > r.Size() ||
			!bridgeImage(io.NewSectionReader(r, int64(arch.Offset), int64(arch.Size))) {
			return false
		}
		seen[cpu] = true
	}
	return true
}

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
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, errInstaller
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, errInstaller
	}
	data, err := io.ReadAll(io.LimitReader(f, st.Size()+1))
	if err != nil || int64(len(data)) != st.Size() || !validBridge(data) {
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
		if check.Run() != nil {
			os.Remove(name)
			return "", errSignature
		}
	}
	if err != nil {
		os.Remove(name)
		return "", errInstaller
	}
	return name, nil
}

// Never create a lock inside an unverified directory. An advisory lock on
// the directory itself covers reads of the previous version and both renames.
func lockInstallDir(home string, rollback bool) (*os.File, error) {
	dir := home
	for _, part := range []string{".local", "bin"} {
		dir = filepath.Join(dir, part)
		if !rollback {
			if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
				return nil, errDestination
			}
		}
		st, err := os.Lstat(dir)
		if rollback && os.IsNotExist(err) {
			return nil, errRollback
		}
		if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
			return nil, errDestination
		}
		if sys, ok := st.Sys().(*syscall.Stat_t); !ok || int(sys.Uid) != os.Geteuid() {
			return nil, errDestination
		}
	}
	f, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, errDestination
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errBusy
	}
	return f, nil
}

// The previous binary and the executable always live on the destination
// filesystem. A failed preparation cannot truncate a running provider.
func installBinary(home, source string, rollback bool) (string, error) {
	lock, err := lockInstallDir(home, rollback)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	dir := lock.Name()
	dest := filepath.Join(dir, program)
	backup := filepath.Join(dir, "."+program+".previous")
	if rollback {
		source = backup
	}
	body, err := bridgeBytes(source)
	if err != nil {
		if rollback {
			return "", errRollback
		}
		return "", errSource
	}
	old, err := bridgeBytes(dest)
	if err != nil && !os.IsNotExist(err) {
		return "", errExisting
	}
	if !rollback {
		if _, err := bridgeBytes(backup); err != nil && !os.IsNotExist(err) {
			return "", errExisting
		}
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
	if runtime.GOOS != "darwin" {
		return 78, errors.New("安装和恢复仅支持 macOS")
	}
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
