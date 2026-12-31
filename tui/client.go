package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type QueueItem struct {
	ID, Title, TaskKey, Provider, Model, Skill, Prompt, Rationale, Status string
	Plan                                                                  []string
}
type Snapshot struct {
	Leftovers, Unchecked int
	AuditError           string
	Branch               string
	Trees                []gitTree
	History              archive
	snapshot.Snapshot
	Queue []QueueItem
}
type Client struct {
	dir, pid, addr string
	http           *http.Client
}

func Attach(dir string, port int) (*Client, error) {
	data, err := os.ReadFile(filepath.Join(dir, "noodle.lock"))
	missing := fmt.Errorf("当前项目没有可连接的调度器，请在另一终端先运行项目的 Noodle 启动脚本")
	if err != nil {
		return nil, missing
	}
	pid := strings.TrimSpace(string(data))
	if n, e := strconv.Atoi(pid); e != nil || n < 1 {
		return nil, missing
	}
	if err := exec.Command("/usr/sbin/lsof", "-nP", "-a", "-p", pid, filepath.Join(dir, "noodle.lock")).Run(); err != nil {
		return nil, missing
	}
	if port == 0 {
		port = 3000
	}
	// Bind to the listener owned by this project's lock holder, even when another project uses the default port.
	out, err := exec.Command("/usr/sbin/lsof", "-nP", "-a", "-p", pid, "-iTCP", "-sTCP:LISTEN", "-Fn").Output()
	if err != nil {
		return nil, missing
	}
	for _, l := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(l, "n127.0.0.1:") {
			continue
		}
		p, e := strconv.Atoi(strings.TrimPrefix(l, "n127.0.0.1:"))
		if e != nil || p < port || p > port+10 {
			continue
		}
		c := &Client{dir, pid, "http://" + l[1:], &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
		if _, e = c.load(""); e == nil {
			return c, nil
		} else {
			return nil, e
		}
	}
	return nil, missing
}
func (c *Client) load(detail string) (Snapshot, error) {
	var s Snapshot
	b, err := os.ReadFile(filepath.Join(c.dir, "noodle.lock"))
	if err != nil || strings.TrimSpace(string(b)) != c.pid {
		return s, fmt.Errorf("调度器已更换，请退出后重新连接")
	}
	resp, err := c.http.Get(c.addr + "/api/snapshot")
	if err != nil {
		return s, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return s, fmt.Errorf("snapshot: %s", resp.Status)
	}
	if err = json.NewDecoder(resp.Body).Decode(&s.Snapshot); err != nil {
		return s, err
	}
	if s.UpdatedAt.IsZero() {
		return s, fmt.Errorf("无效的 Noodle 快照")
	}
	for _, list := range [][]Session{s.Active, s.Sessions, s.Recent} {
		for i := range list {
			list[i].ContextWindowUsagePct /= 100
		}
	}
	for _, review := range s.PendingReviews {
		s.ActionNeeded = append(s.ActionNeeded, review.OrderID)
	}
	for _, o := range s.Orders {
		q := QueueItem{ID: o.ID, Title: o.Title, Plan: o.Plan, Rationale: o.Rationale, Status: o.Status}
		for _, a := range o.Stages {
			q.Provider, q.Model, q.TaskKey, q.Skill, q.Prompt = a.Provider, a.Model, a.TaskKey, a.Skill, a.Prompt
			if a.Status != "completed" && a.Status != "done" && a.Status != "skipped" {
				break
			}
		}
		s.Queue = append(s.Queue, q)
	}
	if detail != "" && filepath.Base(detail) == detail && detail != ".." {
		if s.EventsBySession == nil {
			s.EventsBySession = map[string][]EventLine{}
		}
		lines, e := snapshot.ReadSessionEvents(c.dir, detail)
		if e != nil {
			return s, e
		}
		s.EventsBySession[detail] = lines
	}
	annotate(c.dir, &s, detail)
	return s, nil
}

func (c *Client) send(cmd loop.ControlCommand) error {
	if _, err := c.load(""); err != nil {
		return err
	}
	data, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	resp, err := c.http.Post(c.addr+"/api/control", "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("调度器未接收指令 %s", resp.Status)
	}
	var ack loop.ControlAck
	if err = json.NewDecoder(resp.Body).Decode(&ack); err != nil {
		return err
	}
	if ack.Status != "ok" || ack.ID != cmd.ID {
		return fmt.Errorf("未确认接收 %s", cmd.Action)
	}
	return nil
}

// A PID file survives shutdown. Check the actual project lock descriptor.
func LockHeld(dir string) bool {
	path := filepath.Join(dir, "noodle.lock")
	b, e := os.ReadFile(path)
	if e != nil {
		return false
	}
	pid := strings.TrimSpace(string(b))
	n, e := strconv.Atoi(pid)
	return e == nil && n > 0 && exec.Command("/usr/sbin/lsof", "-nP", "-a", "-p", pid, path).Run() == nil
}
func (c *Client) StopIdle() error {
	s, e := c.load("")
	if e != nil {
		return e
	}
	if len(s.Active) > 0 || s.LoopState == "draining" || len(s.Orders) > 0 && s.LoopState != "idle" {
		return fmt.Errorf("仍有运行中或排队的任务，请先在面板检查")
	}
	if !LockHeld(c.dir) {
		return fmt.Errorf("项目锁已释放")
	}
	pid, e := strconv.Atoi(c.pid)
	if e != nil || pid < 2 {
		return fmt.Errorf("调度器 PID 无效")
	}
	p, e := os.FindProcess(pid)
	if e != nil {
		return e
	}
	if e = p.Signal(os.Interrupt); e != nil {
		return e
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ticker.C:
			if !LockHeld(c.dir) {
				fmt.Println("当前项目调度器已停止")
				return nil
			}
		case <-deadline.C:
			return fmt.Errorf("已请求正常退出，尚未确认停止，没有强制结束进程")
		}
	}
}
