package tui

import (
	"encoding/json"
	"fmt"
	"io"
	"lazynoodle/internal/acceptance"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/loop"
)

func failedFactory(t *testing.T) Workspace {
	t.Helper()
	w := recoveryFixture(t)
	w.available = map[string]bool{"codex": true, "claude": true, "agy": true}
	w.client.review = jetReview
	run := w.team
	run.Phase = preview
	run.Failure = nil
	run.Problem = ""
	run.Started = time.Now().UTC()
	run.Factory = w.factoryDraft()
	if run.Factory == nil || !run.validFactory() {
		t.Fatal("missing factory", run)
	}
	run.Phase = executing
	order := run.Steps[1].Work.ID
	name := order + "-0-execute"
	w.snapshot.History.Index = map[string]record{"session": {ID: "session", Order: order, Tree: name, Agent: run.Steps[1].Work.Agent}}
	w.snapshot.History.events.stages = map[string]stageRef{"session": {Session: "session", Order: order, Reason: "HTTP 429"}}
	w.snapshot.Trees = []gitTree{{Name: name, Head: strings.Repeat("a", 40), audit: delivery{Base: "main"}}}
	return w
}

func TestFactoryRestartReviewAndDependencies(t *testing.T) {
	w := failedFactory(t)
	run := w.team
	x := &run.Steps[1]
	original := x.Work
	if w.dispatchTeam() != nil || run.Phase != executing || !run.validFactory() || x.Work.Agent == original.Agent || x.Work.ID != original.ID+"-retry" || !run.Steps[0].Work.Done || x.Review.Agent == x.Work.Agent {
		t.Fatal("bad replan", run)
	}
	store := runStore{path: filepath.Join(t.TempDir(), "run.json")}
	if err := store.save(run); err != nil {
		t.Fatal(err)
	}
	var err error
	w.team, err = store.load()
	if err != nil {
		t.Fatal(err)
	}
	run = w.team
	x = &run.Steps[1]
	w.snapshot.Active = []Session{{Provider: x.Work.Agent}}
	if w.dispatchTeam() != nil || x.Work.Sent {
		t.Fatal("provider limit")
	}
	w.snapshot.Active = nil
	if w.dispatchTeam() == nil || !x.Work.Sent || run.Sending != x.Work.ID || strings.Count(x.Work.Prompt, "Upstream") != 1 {
		t.Fatal("resume", run)
	}
	if w.dispatchTeam() != nil {
		t.Fatal("duplicate")
	}
	run.Sending = ""
	head := strings.Repeat("c", 40)
	w.snapshot.PendingReviews = []loop.PendingReviewItem{{Provider: x.Work.Agent, OrderID: x.Work.ID, SessionID: "worker", WorktreeName: "retry"}}
	w.snapshot.Trees = []gitTree{{Name: "retry", Head: head}}
	if run.next(w.snapshot) != &x.Review {
		t.Fatal("review missing", run)
	}
	x.Review.Sent = true
	if _, blocked := run.mergeWarning(x.Work.ID, head); !blocked {
		t.Fatal("premature merge")
	}
	w.snapshot.History.events.terminal[x.Review.ID] = terminalEvent{session: "peer"}
	w.snapshot.History.Index["peer"] = record{ID: "peer", Agent: x.Review.Agent, Order: x.Review.ID, Body: fmt.Sprintf(`{"head":"%s","verdict":"pass","summary":"tested"}`, head)}
	if run.next(w.snapshot) != nil || x.Verdict.Result != "pass" {
		t.Fatal("peer check", run)
	}
	if _, blocked := run.mergeWarning(x.Work.ID, head); blocked {
		t.Fatal("current head blocked")
	}
	if !run.reviewMatches(x.Work.ID, "worker", x.Work.Agent) || run.reviewMatches(x.Work.ID, "wrong", x.Work.Agent) {
		t.Fatal("session binding")
	}
	if _, blocked := run.mergeWarning(x.Work.ID, "changed"); !blocked {
		t.Fatal("stale approval")
	}
	w.snapshot.PendingReviews = nil
	w.snapshot.History.events.terminal[x.Work.ID] = terminalEvent{session: "worker"}
	if run.next(w.snapshot) != &run.Steps[2].Work {
		t.Fatal("no release", run)
	}
	run.Steps[2].Work.Sent = true
	w.snapshot.History.events.terminal[run.Steps[2].Work.ID] = terminalEvent{session: "last"}
	if run.next(w.snapshot) != nil || run.Phase != finished {
		t.Fatal("goal unfinished", run)
	}
}

func TestFactoryStops(t *testing.T) {
	for name, fn := range map[string]func(*Workspace){
		"untracked": func(w *Workspace) { w.snapshot.Trees[0].audit.Untracked = 1 },
		"dirty":     func(w *Workspace) { w.snapshot.Trees[0].audit.Tracked = 1 },
		"missing":   func(w *Workspace) { w.snapshot.Trees = nil },
		"expired":   func(w *Workspace) { w.team.Started = time.Now().Add(-5 * time.Hour) },
		"occupied":  func(w *Workspace) { w.snapshot.Trees[0].audit.Owner = "active" },
		"ambiguous": func(w *Workspace) { w.snapshot.Trees = append(w.snapshot.Trees, w.snapshot.Trees[0]) },
		"unknown":   func(w *Workspace) { w.snapshot.Trees[0].audit.Problem = "timeout" },
		"provider":  func(w *Workspace) { w.client.review = unknownReview },
		"budget":    func(w *Workspace) { w.snapshot.History.Records = []record{{Order: w.team.Plan.ID, ReportedUSD: 100}} },
		"permission": func(w *Workspace) {
			r := w.snapshot.History.events.stages["session"]
			r.Reason = "permission denied"
			w.snapshot.History.events.stages["session"] = r
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := failedFactory(t)
			fn(&w)
			if w.dispatchTeam() != nil || w.dispatchTeam() != nil || w.team.Phase != halted {
				t.Fatal("must stop", w.team)
			}
		})
	}
	w := failedFactory(t)
	w.dispatchTeam()
	w.snapshot.Trees[0].audit.Untracked = 1
	if w.dispatchTeam() != nil || w.team.Phase != halted {
		t.Fatal("post-restart change missed")
	}
}

func TestFactoryCommitPreserved(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		b, e := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	w := failedFactory(t)
	name := w.snapshot.Trees[0].Name
	dir := filepath.Join(root, ".noodle")
	tree := filepath.Join(root, ".worktrees", name)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	git(root, "init", "-qb", "main")
	git(root, "commit", "--allow-empty", "-qm", "base")
	git(root, "worktree", "add", "-qb", name, tree)
	if err := os.WriteFile(filepath.Join(tree, "src"), []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	auditTrees(dir, &w.snapshot)
	if !strings.Contains(w.snapshot.recoveryPreview(w.team.Steps[1].Work.ID, "session"), "src") {
		t.Fatal("untracked not visible", w.snapshot.Trees)
	}
	git(tree, "add", "src")
	git(tree, "commit", "-qm", "partial")
	head := git(tree, "rev-parse", "HEAD")
	auditTrees(dir, &w.snapshot)
	if w.dispatchTeam() != nil || !w.canRecover() || w.team.Phase != halted {
		t.Fatal("expected manual handoff", w.team, w.snapshot.Trees)
	}
	store := runStore{path: filepath.Join(dir, "run.json")}
	if e := store.save(w.team); e != nil {
		t.Fatal(e)
	}
	w.teamKey(tea.KeyPressMsg{Code: 'r'})
	w.snapshot.Trees[0].Head = strings.Repeat("2", 40)
	if w.confirmRecovery() {
		t.Fatal("accepted changed commit")
	}
	auditTrees(dir, &w.snapshot)
	w.teamKey(tea.KeyPressMsg{Code: 'r'})
	if !w.confirmRecovery() {
		t.Fatal("handoff rejected")
	}
	if err := store.change(w.team, halted); err != nil {
		t.Fatal(err)
	}
	w.team, err = store.load()
	if err != nil {
		t.Fatal(err)
	}
	if w.dispatchTeam() == nil || !strings.Contains(w.team.Steps[1].Work.Prompt, head) {
		t.Fatal("missing source", w.team)
	}
	if git(tree, "rev-parse", "HEAD") != head || git(tree, "show", "HEAD:src") != "retained" || git(tree, "status", "--porcelain") != "" {
		t.Fatal("changed source")
	}
	// Exercise the real verification contract and a manual merge in this
	// disposable repository. No real scheduler, agent credentials or user data.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	x := &w.team.Steps[1]
	w.team.Sending = ""
	retry := x.Work.ID + "-0-execute"
	retryPath := filepath.Join(root, ".worktrees", retry)
	git(root, "worktree", "add", "-qb", retry, retryPath)
	git(retryPath, "restore", "--source", head, "--", "src")
	git(retryPath, "add", "src")
	git(retryPath, "commit", "-qm", "independent delivery")
	commit := git(retryPath, "rev-parse", "HEAD")
	p := loop.PendingReviewItem{OrderID: x.Work.ID, Provider: x.Work.Agent, WorktreeName: retry, WorktreePath: retryPath, SessionID: "new-worker"}
	w.snapshot.PendingReviews = []loop.PendingReviewItem{p}
	raw, err := json.Marshal(map[string]any{"items": w.snapshot.PendingReviews})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "pending-review.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	auditTrees(dir, &w.snapshot)
	if w.team.next(w.snapshot) != &x.Review {
		t.Fatal("review", w.team.Problem)
	}
	x.Review.Sent = true
	w.snapshot.History.events.terminal[x.Review.ID] = terminalEvent{session: "peer"}
	w.snapshot.History.Index["peer"] = record{ID: "peer", Agent: x.Review.Agent, Order: x.Review.ID, Body: fmt.Sprintf(`{"head":"%s","verdict":"pass","summary":"inspected"}`, commit)}
	if w.team.next(w.snapshot) != nil || !w.team.reviewMatches(p.OrderID, p.SessionID, p.Provider) {
		t.Fatal("review identity")
	}
	if _, blocked := w.team.mergeWarning(x.Work.ID, commit); blocked {
		t.Fatal("review gate")
	}
	path, err := ContractPath(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = acceptance.Init(path); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("version=1\nallow=['src']\n[[checks]]\nname='check'\nargv=['test','-s','src']\ntimeout_seconds=5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var candidate gitTree
	for _, v := range w.snapshot.Trees {
		if v.Name == retry {
			candidate = v
		}
	}
	if requireVerification(root, p, candidate, true) == nil {
		t.Fatal("missing checks accepted")
	}
	if ev, e := VerifyOrder(root, x.Work.ID, true, io.Discard); e != nil || ev.State != "passed" {
		t.Fatal(ev, e)
	}
	if err = requireVerification(root, p, candidate, true); err != nil {
		t.Fatal(err)
	}
	git(root, "merge", "--ff-only", commit)
	if git(root, "show", "HEAD:src") != "retained" || git(tree, "rev-parse", "HEAD") != head {
		t.Fatal("lost prior work")
	}

}

func TestFactoryPreviewAndCriticalPath(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		w := teamTouchFixture(preview)
		w.client = &Client{review: managedReview, pid: "42"}
		w.available = map[string]bool{"codex": true, "claude": true}
		r := newTeam("重新规划")
		r.acceptPlan(`{"tasks":[{"role":"build","prompt":"small","files":["a"]},{"role":"build","prompt":"blocker","files":["b"]},{"role":"ui","prompt":"dependent","files":["c"],"after":[2]}]}`)
		w.team = r
		for i := range 6 {
			w.snapshot.History.Records = append(w.snapshot.History.Records, record{ID: fmt.Sprint(i), Agent: "codex", Step: "build", State: "failed"})
		}
		key := func(k rune) { w.teamKey(tea.KeyPressMsg{Code: k}) }
		key('a')
		if r.Factory == nil || r.Factory.Routes[0].Known != 6 || r.Factory.Routes[0].Passed != 0 || r.Factory.Routes[2].Known != 0 || r.Factory.Routes[0].NextReviewer != "codex" {
			t.Fatal("project evidence", r.Factory)
		}
		for _, n := range []int{28, 34, 45, 67, 110} {
			w.width = n
			if !strings.Contains(strings.Join(w.teamLines(), ""), "Agent Factory") {
				t.Fatal("missing preview", n)
			}
		}
		key('m')
		key('c')
		if r.Factory.Minutes != 240 || r.Factory.Limits["codex"] != 2 || r.Factory.Limits["claude"] != 1 || r.Phase != preview {
			t.Fatal("caps")
		}
		r.Phase = executing
		r.Started = time.Now()
		if r.next(w.snapshot) != &r.Steps[1].Work {
			t.Fatal("critical path")
		}
		r.Steps[1].Work.Sent = true
		w.snapshot.MaxConcurrency = 1
		if r.next(w.snapshot) != nil {
			t.Fatal("global limit")
		}
		w.snapshot.MaxConcurrency = 4
		r.Factory.Limits["codex"] = 1
		if r.next(w.snapshot) != nil {
			t.Fatal("submitted work must reserve a slot")
		}
		r.Factory.Limits["codex"] = 2
		if r.next(w.snapshot) != &r.Steps[0].Work {
			t.Fatal("available slot")
		}
		r.Factory.Limits["codex"] = 0
		if r.validFactory() {
			t.Fatal("invalid persisted cap")
		}
	}
}

func TestFactoryReplansOnlyUnsent(t *testing.T) {
	w := failedFactory(t)
	run := w.team
	y := run.Steps[1]
	y.Work.ID = run.Plan.ID + "-4"
	y.Work.Sent = false
	y.Review.ID = y.Work.ID + "-check"
	run.Steps = append(run.Steps, y)
	run.Factory.Routes = append(run.Factory.Routes, run.Factory.Routes[1])
	if w.dispatchTeam() != nil || run.Steps[3].Work.Agent == y.Work.Agent || run.Steps[3].Work.Sent || run.Steps[3].Work.ID != y.Work.ID || !run.validFactory() {
		t.Fatal("failed to rotate unsent step")
	}
	if !run.Steps[0].Work.Done || run.Steps[2].After[0] != 2 {
		t.Fatal("changed completed work or dependencies")
	}
	if w.dispatchTeam() == nil {
		t.Fatal("expected fallback")
	}
	run.Sending = ""
	x := &run.Steps[1]
	w.snapshot.History.events.terminal[x.Work.ID] = terminalEvent{failed: true, session: "again"}
	if w.dispatchTeam() != nil || run.Phase != halted {
		t.Fatal("repeated failure")
	}
}

func TestFactoryReportCannotAuthorizeSwitch(t *testing.T) {
	w := failedFactory(t)
	r := w.snapshot.History.Index["session"]
	r.Body = "HTTP 429"
	w.snapshot.History.Index["session"] = r
	ref := w.snapshot.History.events.stages["session"]
	ref.Reason = "agent failed"
	w.snapshot.History.events.stages["session"] = ref
	if w.dispatchTeam() != nil || w.team.Phase != halted || w.team.Factory.Routes[1].Switched {
		t.Fatal("untrusted model output triggered switching")
	}
}

func TestFactoryProjectMemory(t *testing.T) {
	w := failedFactory(t)
	old := w.team
	old.Phase = halted
	store := runStore{filepath.Join(t.TempDir(), "state.json")}
	if err := store.save(old); err != nil {
		t.Fatal(err)
	}
	next := newTeam("next")
	next.Phase = planning
	if err := store.change(next, proposed); err != nil {
		t.Fatal(err)
	}
	run, err := store.load()
	if err != nil {
		t.Fatal(err)
	}
	w.snapshot.History.Records = []record{{Order: old.Steps[1].Work.ID, Step: "execute", Title: "ui"}}
	if run.projectSamples(w.snapshot).History.Records[0].Step != "build" || w.snapshot.History.Records[0].Step != "execute" {
		t.Fatal("role history not isolated")
	}
	if _, blocked := run.mergeWarning(old.Steps[1].Work.ID, "any"); !blocked {
		t.Fatal("unapproved work escaped")
	}
}

func TestFactoryHTTPDispatchOnce(t *testing.T) {
	w := failedFactory(t)
	dir := t.TempDir()
	w.runtimeDir = dir
	store := runStore{filepath.Join(dir, "state.json")}
	if err := store.save(w.team); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "noodle.lock"), []byte("17"), 0600); err != nil {
		t.Fatal(err)
	}
	commands := make(chan loop.ControlCommand, 4)
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/snapshot" {
			fmt.Fprint(out, `{"updated_at":"2026-01-01T00:00:00Z","mode":"supervised","loop_state":"idle"}`)
			return
		}
		var cmd loop.ControlCommand
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			t.Error(err)
			return
		}
		current, err := store.load()
		if err != nil || current.Sending != cmd.OrderID {
			t.Error("intent not durable")
			return
		}
		commands <- cmd
		json.NewEncoder(out).Encode(loop.ControlAck{ID: cmd.ID, Status: "ok"})
	}))
	defer server.Close()
	w.client = &Client{dir, "17", server.URL, server.Client(), jetReview}
	id := w.team.Plan.ID
	for range 3 {
		if more, err := store.advance(&w, id); err != nil || !more {
			t.Fatal(err, w.team.Problem)
		}
	}
	if len(commands) != 1 {
		t.Fatal("unexpected dispatch count", len(commands))
	}
	cmd := <-commands
	if cmd.OrderID != id+"-2-retry" || cmd.Provider != w.team.Factory.Routes[1].Alternate || cmd.Model != "default" || !strings.Contains(cmd.Prompt, "keep scope") {
		t.Fatal(cmd)
	}
}
