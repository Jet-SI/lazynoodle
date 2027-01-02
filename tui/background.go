package tui

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"time"
)

// Only the user's private state directory is trusted to hold dispatch intent.
// A checkout cannot start a team by supplying its own plan file.
type runStore struct{ path string }

func storeFor(dir string) (runStore, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return runStore{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return runStore{}, err
	}
	folder := filepath.Join(home, ".local", "state", "lazynoodle", "teams")
	return runStore{filepath.Join(folder, fmt.Sprintf("%x.json", sha256.Sum256([]byte(root))))}, nil
}
func (s runStore) lock(kind string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.path+kind, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	flags := syscall.LOCK_EX
	if kind == ".worker" {
		flags |= syscall.LOCK_NB
	}
	if err = syscall.Flock(int(f.Fd()), flags); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func (s runStore) load() (*teamRun, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t teamRun
	if err = json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	if t.Plan.ID == "" || t.Phase < planning || t.Phase > halted || t.Template < 0 || t.Template > builtinCount || len(t.Steps) > 6 {
		return nil, errors.New("invalid team state")
	}
	for i, x := range t.Steps {
		if !modelID.MatchString(x.model()) {
			return nil, errors.New(tr("团队模型 ID 无效", "Invalid team model ID"))
		}
		for _, n := range x.After {
			if n < 1 || n > i {
				return nil, errors.New("invalid team dependency")
			}
		}
	}
	if !t.validFactory() {
		return nil, errors.New("invalid factory checkpoint")
	}
	if t.RetryAgent != "" && (t.Phase != executing || !t.validReplacement(t.RetryAgent)) {
		return nil, errors.New("invalid retry provider")
	}
	if t.Failure != nil && (t.Phase != halted && t.Phase != executing || t.failedStep() == nil) {
		return nil, errors.New(tr("团队失败记录无效", "Invalid team failure record"))
	}
	return &t, nil
}
func (s runStore) save(t *teamRun) error {
	// The active checkpoint is the sole source of truth until another run
	// replaces it. A failed atomic rename must leave the draft untouched.
	if t.Ticket != nil && !workID.MatchString(t.Plan.ID) {
		return errors.New("invalid ticket ID")
	}
	return s.saveRaw(t)
}
func (s runStore) saveRaw(t *teamRun) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if prev, e := os.ReadFile(s.path); e == nil && bytes.Equal(prev, b) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".run-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path)
}
func (s runStore) change(t *teamRun, from teamPhase) error {
	l, err := s.lock(".lock")
	if err != nil {
		return err
	}
	defer l.Close()
	prev, err := s.load()
	if err != nil {
		return err
	}
	if from == proposed {
		if t.Ticket != nil {
			draft, err := s.readTicket(t.Plan.ID)
			if err != nil {
				return err
			}
			if draft.Phase != preview || !draft.Started.IsZero() || t.Scheduler == "" {
				return errors.New("ticket already started or scheduler missing")
			}
			draft.Phase = executing
			draft.Scheduler = t.Scheduler
			if !reflect.DeepEqual(draft, t) {
				return errors.New("ticket changed")
			}
			t.Started = time.Now().UTC()
		}
		if prev != nil {
			t.Roles = prev.rememberRoles()
			t.Superseded = append([]string(nil), prev.Superseded...)
			if prev.Factory != nil {
				for _, x := range prev.Steps {
					if x.Work.Sent && !x.Work.Done && x.Verdict.Result != "pass" {
						t.Superseded = append(t.Superseded, x.Work.ID)
					}
				}
			}
		}
		if prev != nil && prev.Phase < finished {
			return errors.New(tr("已有团队任务，请刷新", "Another team is active"))
		}
		// Archive before replacing the active checkpoint, under the admission lock.
		// If replacement fails, both copies still describe the previous run.
		if prev != nil && prev.Ticket != nil {
			if !workID.MatchString(prev.Plan.ID) {
				return errors.New("invalid previous ticket ID")
			}
			if err := s.ticket(prev.Plan.ID).saveRaw(prev); err != nil {
				return err
			}
		}
	} else if prev == nil || prev.Plan.ID != t.Plan.ID || prev.Phase != from {
		return errors.New(tr("团队状态已变化，请刷新", "Team changed. Refresh first."))
	}
	if from == halted {
		// Compare the entire checkpoint, including the exact failed session.
		// A stale panel cannot approve another failure of the same plan.
		if t.RetryAgent != "" && !prev.validReplacement(t.RetryAgent) {
			return errors.New(tr("改派目标无效", "Invalid replacement"))
		}
		if prev.Factory != nil && t.Factory != nil && factoryHash.MatchString(t.Factory.ApprovedHead) {
			prev.Factory.ApprovedHead = t.Factory.ApprovedHead
		}
		prev.Phase, prev.Problem, prev.RetryAgent = executing, "", t.RetryAgent
		if prev.Failure == nil || prev.Sending != "" || !reflect.DeepEqual(prev, t) {
			return errors.New(tr("失败记录已变化，请刷新", "Failure changed. Refresh first."))
		}
	}
	if t.Phase == halted && prev != nil {
		prev.stop(t.Problem)
		t = prev
	}
	return s.save(t)
}

// Compare the displayed action under the worker's admission lock. Never
// replace newer job state (especially Sending) with the panel's snapshot.
func (s runStore) togglePause(view *teamRun, pid string) (*teamRun, error) {
	l, err := s.lock(".lock")
	if err != nil {
		return nil, err
	}
	defer l.Close()
	t, err := s.load()
	if err != nil {
		return nil, err
	}
	if t == nil || t.Plan.ID != view.Plan.ID || t.Scheduler != pid || view.Scheduler != pid ||
		t.Phase != view.Phase || (t.Phase != planning && t.Phase != executing) || t.Paused != view.Paused {
		return nil, errors.New(tr("团队状态已变化，请刷新", "Team changed. Refresh first."))
	}
	t.Paused = !t.Paused
	return t, s.save(t)
}

func (w *Workspace) persistTeam(from teamPhase) {
	t := w.team
	s, err := storeFor(w.runtimeDir)
	if from == proposed {
		t.Scheduler = w.client.pid
		if t.Ticket == nil {
			t.Retry = RetryOnce
			t.Backup = Fallback
		}
	}
	if err == nil {
		err = s.change(t, from)
	}
	if err != nil {
		w.statusLine = one(err.Error())
		w.teamOpen = false
		w.team = nil
		return
	}
	if t.Phase == halted {
		return
	}
	if err = launchWorker(w.client, t); err != nil {
		w.statusLine = one(err.Error())
	}
}
func launchWorker(c *Client, t *teamRun) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	lang := "zh"
	if english {
		lang = "en"
	}
	cmd := exec.Command(exe, "--team-worker", t.Plan.ID, "--project-dir", filepath.Dir(c.dir), "--lang", lang)
	// Pass only the verified scheduler identity to this worker. Never restore
	// review capability from a project file or saved team plan.
	managed := ""
	if c.review == managedReview {
		managed = c.pid
	}
	cmd.Env = append(os.Environ(), "LAZYNOODLE_WORKER_PARENT_SCHEDULER="+managed)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
func (w *Workspace) syncTeam() {
	if w.client == nil || (w.team != nil && w.team.Phase == proposed) {
		return
	}
	s, err := storeFor(w.runtimeDir)
	if err != nil {
		return
	}
	t, err := s.load()
	if err != nil {
		w.statusLine = one(err.Error())
		return
	}
	if t == nil {
		return
	}
	if t.Phase >= finished {
		w.lastTeam = t
		if w.dismissed == t.Plan.ID {
			return
		}
	}
	if w.team == nil || w.team.Phase != t.Phase {
		w.teamScroll = 0
	}
	// The persisted preview is immutable until a client confirms or cancels.
	// Keep local budget and provider selections across snapshot refreshes.
	if w.team != nil && w.team.Phase == preview && t.Phase == preview && w.team.Plan.ID == t.Plan.ID && t.Scheduler == w.client.pid {
		return
	}
	if t.Phase == halted && w.team != nil && w.team.confirmRetry {
		t.confirmRetry, t.retryChoice = true, w.team.retryChoice
		if !reflect.DeepEqual(t, w.team) {
			t.confirmRetry, t.retryChoice = false, ""
		}
	}
	w.team = t
	if t.Phase == executing || t.Phase == planning || t.Phase == preview {
		if t.Scheduler != w.client.pid {
			from := t.Phase
			t.stop(tr("调度器已更换，已停止派发", "Scheduler changed. Dispatch stopped."))
			_ = s.change(t, from)
			return
		}
		if t.Phase == preview {
			return
		}
		if l, e := s.lock(".worker"); e == nil {
			l.Close()
			if time.Since(w.lastStart) > 10*time.Second {
				w.lastStart = time.Now()
				if e = launchWorker(w.client, t); e != nil {
					w.statusLine = one(e.Error())
				}
			}
		}
	}
}

// The worker holds a separate lease for its lifetime. Never replay a command
// if the process died between durable intent and the scheduler's response.
func RunTeamWorker(dir, id string, port int) error {
	s, err := storeFor(dir)
	if err != nil {
		return err
	}
	lease, err := s.lock(".worker")
	if err != nil {
		return err
	}
	defer lease.Close()
	t, err := s.load()
	if err != nil {
		return err
	}
	if t == nil || t.Plan.ID != id || (t.Phase != planning && t.Phase != executing) {
		return nil
	}
	c, err := Attach(dir, port)
	if err != nil || c.pid != t.Scheduler || t.Sending != "" {
		from := t.Phase
		t.stop(tr("连接已变化或上次派发未确认，请核对队列", "Connection changed or dispatch unconfirmed. Check queue."))
		return s.change(t, from)
	}
	if c.pid == os.Getenv("LAZYNOODLE_WORKER_PARENT_SCHEDULER") {
		c.review = managedReview
	}
	RetryOnce, Fallback = t.Retry, t.Backup
	w := NewWorkspace(Options{RuntimeDir: dir, Client: c})
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		snap, err := c.load("")
		if err != nil {
			from := t.Phase
			t.stop(one(err.Error()))
			return s.change(t, from)
		}
		snap.History = loadArchive(dir, w.snapshot.History, snap)
		if t.Factory != nil && len(snap.History.events.terminal) > 0 && factoryNeedsAudit(t, snap) {
			auditTrees(dir, &snap)
		} else if len(snap.PendingReviews) > 0 {
			snap.Branch, snap.Trees = worktrees(filepath.Dir(dir))
		}
		w.snapshot = snap
		more, e := s.advance(&w, id)
		if w.team != nil {
			t = w.team
		}
		if e != nil || !more {
			return e
		}
		<-tick.C
	}
}
func (s runStore) advance(w *Workspace, id string) (bool, error) {
	l, err := s.lock(".lock")
	if err != nil {
		return false, err
	}
	t, err := s.load()
	if err != nil || t == nil || t.Plan.ID != id || (t.Phase != planning && t.Phase != executing) {
		l.Close()
		return false, err
	}
	w.team = t
	cmd := w.dispatchTeam()
	err = s.save(t)
	l.Close()
	if err != nil {
		return false, err
	}
	if cmd == nil {
		return t.Phase == planning || t.Phase == executing, nil
	}
	// Do not hold the state lock over HTTP. X may stop the run while the
	// admitted task is in flight. A late ack must never revive that run.
	return s.acknowledge(id, cmd().(teamAck))
}

func (s runStore) acknowledge(id string, ack teamAck) (bool, error) {
	l, err := s.lock(".lock")
	if err != nil {
		return false, err
	}
	defer l.Close()
	t, err := s.load()
	if err != nil || t == nil || t.Plan.ID != id || t.Phase >= finished || t.Sending != ack.ID {
		return false, err
	}
	if ack.err != nil {
		t.stop(tr("未确认接收，请检查队列 · ", "Unconfirmed. Check queue · ") + one(ack.err.Error()))
	} else {
		t.Sending = ""
	}
	return t.Phase != halted, s.save(t)
}
