package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"lazynoodle/tui"
)

func (b bootstrap) safeRuntime(dir string) (bool, error) {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, errors.New(b.tr(".noodle 必须是实际目录", ".noodle must be a real directory"))
	}
	info, err = os.Lstat(filepath.Join(dir, "noodle.lock"))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > 128 {
		return false, errors.New(b.tr("不安全的 noodle.lock", "Unsafe noodle.lock"))
	}
	return true, nil
}

// Failure to fetch a snapshot doesn't establish that the scheduler is offline.
func (b bootstrap) check(dir string, port int) (*tui.Client, error) {
	exists, err := b.safeRuntime(dir)
	if err != nil || !exists {
		return nil, err
	}
	if client, err := b.probe(dir, port); err == nil {
		return client, nil
	}
	lock := filepath.Join(dir, "noodle.lock")
	f, err := os.OpenFile(lock, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	busy := errors.New(b.tr("调度器可能仍在运行，拒绝重复启动。请运行 lazynoodle doctor", "Scheduler may be running. Refusing duplicate start. Run lazynoodle doctor"))
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return nil, busy
	}
	data, err := io.ReadAll(io.LimitReader(f, 129))
	if err != nil {
		return nil, err
	}
	if s := strings.TrimSpace(string(data)); s != "" {
		pid, err := strconv.ParseInt(s, 10, 32)
		if err != nil || pid <= 0 || syscall.Kill(int(pid), 0) != syscall.ESRCH {
			return nil, busy
		}
	}
	return nil, nil
}

func (b bootstrap) start(bin, dir string, cfg connectionConfig, data []byte) (result error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.Command(bin, "start")
	cmd.Dir = b.root
	// Derive PWD from the resolved project directory, including symlink launches.
	for _, v := range cmd.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch key {
		case "NOODLE_PROJECT_DIR", "NOODLE_SESSION_ID", "NOODLE_WORKTREE", "NOODLE_NO_BROWSER", "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	cmd.Env = append(cmd.Env, "NOODLE_NO_BROWSER=1")

	cleanup, e := b.guard(cmd, data)
	if e != nil {
		return e
	}
	defer cleanup()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("noodle start: %w", err)
	}
	fmt.Fprintf(b.out, "noodle start (PID %d)\n", cmd.Process.Pid)
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		cancel()
	}()
	defer func() {
		select {
		case err := <-done:
			if err == nil {
				err = errors.New(b.tr("意外退出", "unexpected exit"))
			}
			result = errors.Join(result, fmt.Errorf("noodle start: %w", err))
		default:
			// Signal only our direct child, never a PID from the project.
			_ = cmd.Process.Signal(os.Interrupt)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				result = errors.Join(result, errors.New(b.tr("调度器未及时退出，已强制停止", "Scheduler failed to exit in time and was killed")))
			}
			fmt.Fprintln(b.out, b.tr("本次调度器已停止。", "Stopped the scheduler started by this wizard."))
		}
	}()
	timeout := time.NewTimer(b.timeout)
	defer timeout.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timeout.C:
			return errors.New(b.tr("等待调度器超时，请运行 lazynoodle doctor", "Scheduler timed out. Run lazynoodle doctor"))
		case <-tick.C:
			exists, err := b.safeRuntime(dir)
			if err != nil {
				return err
			}
			if !exists {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, "noodle.lock"))
			if err != nil {
				return err
			}
			if strings.TrimSpace(string(data)) != strconv.Itoa(cmd.Process.Pid) {
				continue
			}
			if client, err := b.probe(dir, cfg.Server.Port); err == nil && ctx.Err() == nil {
				client.MarkManaged(cmd.Process.Pid)
				return b.board(ctx, client, cfg)
			}
		}
	}
}
