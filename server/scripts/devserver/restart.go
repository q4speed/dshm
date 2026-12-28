package main

import (
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// An occupied port alone is never enough to identify our development process.
func stopPrevious(ctx context.Context, address string) error {
	ln, err := net.Listen("tcp", address)
	if err == nil {
		return ln.Close()
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		return err
	}

	pid, err := previousPID(ctx, address)
	if err != nil {
		return fmt.Errorf("%s 已被占用，未停止任何进程。%w", address, err)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	defer process.Release()
	fmt.Printf("正在重启本项目的管理端（PID %d）…\n", pid)
	if err := process.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	// A parent may retain a zombie PID after the listener has been released.
	wait, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-wait.Done():
			return fmt.Errorf("等待管理端释放 %s 失败，未强制结束进程。%w", address, wait.Err())
		case <-tick.C:
			ln, err := net.Listen("tcp", address)
			if err == nil {
				return ln.Close()
			}
			if !errors.Is(err, syscall.EADDRINUSE) {
				return err
			}
		}
	}
}

func previousPID(ctx context.Context, address string) (int, error) {
	uid := strconv.Itoa(os.Getuid())
	out, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-a", "-u", uid, "-iTCP@"+address, "-sTCP:LISTEN", "-t").Output()
	if err != nil {
		return 0, errors.New("无法确认监听进程属于当前用户")
	}
	id := strings.TrimSpace(string(out))
	pid, err := strconv.Atoi(id)
	if err != nil || pid <= 1 || pid == os.Getpid() {
		return 0, errors.New("无法确定唯一的监听进程")
	}

	// macOS lsof reports cwd followed by the executable as the first txt entry.
	out, err = exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-a", "-u", uid, "-p", id, "-d", "cwd,txt", "-Ffn").Output()
	if err != nil {
		return 0, err
	}
	lines := strings.Split(string(out), "\n")
	dir, err := os.Getwd()
	if err != nil || len(lines) < 5 || lines[0] != "p"+id || lines[1] != "fcwd" || lines[2] != "n"+dir || lines[3] != "ftxt" {
		return 0, errors.New("监听进程不属于当前工程目录")
	}
	other, err := buildinfo.ReadFile(strings.TrimPrefix(lines[4], "n"))
	self, ok := debug.ReadBuildInfo()
	if err != nil || !ok || self.Path == "" || other.Path != self.Path {
		return 0, errors.New("监听进程并非本项目的开发服务")
	}
	return pid, nil
}
