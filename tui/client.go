package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"lazynoodle/internal/acceptance"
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
	mergeBlock           string
	activityTail         map[string][]EventLine
	evidence             map[string]acceptance.Evidence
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
	review         reviewMode
}

func Attach(dir string, port int) (*Client, error) {
	c, err := localClient(dir, port)
	if err != nil {
		return nil, err
	}
	_, err = c.load("")
	if err != nil {
		return nil, err
	}
	return c, nil
}
func localClient(dir string, port int) (*Client, error) {
	if _, e := exec.LookPath("lsof"); e != nil {
		return nil, fmt.Errorf("%s", tr("请安装 lsof", "Install lsof to locate the scheduler"))
	}
	data, err := os.ReadFile(filepath.Join(dir, "noodle.lock"))
	missing := fmt.Errorf("%s", tr("当前项目没有可连接的调度器，请在另一终端先运行项目的 Noodle 启动脚本", "No local scheduler found. Start Noodle for this project in another terminal."))
	if err != nil {
		return nil, missing
	}
	pid := strings.TrimSpace(string(data))
	if n, e := strconv.Atoi(pid); e != nil || n < 1 {
		return nil, missing
	}
	if err := exec.Command("lsof", "-nP", "-a", "-p", pid, filepath.Join(dir, "noodle.lock")).Run(); err != nil {
		return nil, missing
	}
	if port == 0 {
		port = 3000
	}
	// Bind to the listener owned by this project's lock holder, even when another project uses the default port.
	out, err := exec.Command("lsof", "-nP", "-a", "-p", pid, "-iTCP", "-sTCP:LISTEN", "-Fn").Output()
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
		c := &Client{dir, pid, "http://" + l[1:], &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nativeReview(pid)}
		return c, nil
	}
	return nil, missing
}
func (c *Client) snapshotOnly() (Snapshot, error) {
	var s Snapshot
	b, err := os.ReadFile(filepath.Join(c.dir, "noodle.lock"))
	if err != nil || strings.TrimSpace(string(b)) != c.pid {
		return s, fmt.Errorf("%s", tr("调度器已更换，请退出后重新连接", "Scheduler changed. Reconnect to continue."))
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
		return s, fmt.Errorf("%s", tr("无效的 Noodle 快照", "Invalid Noodle snapshot"))
	}
	return s, nil
}
func (c *Client) load(detail string) (Snapshot, error) {
	s, err := c.snapshotOnly()
	if err != nil {
		return s, err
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
	s, err := c.load("")
	if err != nil {
		return err
	}
	return c.post(cmd, s.Mode)
}
func (c *Client) checkRouting(a *workSpec) error {
	if c == nil || c.review == unknownReview {
		return reviewError()
	}
	if c.review == managedReview {
		for _, agent := range []string{a.Worker, a.Reviewer} {
			if agent != "codex" && agent != "claude" {
				return fmt.Errorf("%s", tr("托管模式仅支持 Codex 和 Claude", "Managed mode supports Codex and Claude only"))
			}
		}
	}
	return nil
}
func (c *Client) post(cmd loop.ControlCommand, mode string) error {
	if cmd.Action == "merge" {
		if reason := rootMergeBlock(filepath.Dir(c.dir)); reason != "" {
			return fmt.Errorf("%s", reason)
		}
	}
	if dispatchAction(cmd.Action) && (c.review == unknownReview || mode != "supervised") {
		return reviewError()
	}
	if c.review == managedReview && dispatchAction(cmd.Action) && cmd.Provider != "" {
		if (cmd.Provider != "codex" && cmd.Provider != "claude") || !localProviders()[cmd.Provider] {
			return fmt.Errorf("%s", tr("派发受阻：请选用已安装的 Codex 或 Claude", "Dispatch blocked: select installed Codex or Claude"))
		}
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
		return fmt.Errorf(tr("调度器未接收指令 %s", "Scheduler declined the command: %s"), resp.Status)
	}
	var ack loop.ControlAck
	if err = json.NewDecoder(resp.Body).Decode(&ack); err != nil {
		return err
	}
	if ack.Status != "ok" || ack.ID != cmd.ID {
		return fmt.Errorf(tr("未确认接收 %s", "No acknowledgement for %s"), cmd.Action)
	}
	return nil
}
