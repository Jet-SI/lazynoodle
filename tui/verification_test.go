package tui

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/acceptance"
	"lazynoodle/loop"
)

func TestVerificationLifecycle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".noodle")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(cwd string, args ...string) {
		t.Helper()
		if b, err := exec.Command("git", append([]string{"-C", cwd, "-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	git(root, "init", "-qb", "main")
	git(root, "commit", "--allow-empty", "-qm", "base")
	tree := filepath.Join(root, ".worktrees", "task")
	git(root, "worktree", "add", "-qb", "task", tree)
	put(filepath.Join(tree, "valid"), "ok\n")
	git(tree, "add", "valid")
	git(tree, "commit", "-qm", "change")
	r := loop.PendingReviewItem{OrderID: "order", WorktreeName: "task", WorktreePath: tree, SessionID: "session"}
	pending := func() {
		data, _ := json.Marshal(map[string]any{"items": []loop.PendingReviewItem{r}})
		put(filepath.Join(dir, "pending-review.json"), string(data))
	}
	pending()
	_, trees := worktrees(root)
	if len(trees) != 1 {
		t.Fatal(trees)
	}
	tree0 := trees[0]
	if err = requireVerification(root, r, tree0, false); err != nil {
		t.Fatal(err)
	}
	path, err := ContractPath(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = acceptance.Init(path); err != nil {
		t.Fatal(err)
	}
	check := func(run bool, state string) {
		t.Helper()
		e, err := VerifyOrder(root, r.OrderID, run, io.Discard)
		if e.State != state || (err != nil) != (run && state == "failed") {
			t.Fatal(e, err)
		}
		var s Snapshot
		s.PendingReviews = []loop.PendingReviewItem{r}
		auditTrees(dir, &s)
		if s.evidence[r.OrderID].State != state || len(s.verificationLines(r.OrderID)) == 0 {
			t.Fatal(s.evidence)
		}
	}
	merge := func(ok bool) {
		t.Helper()
		m := Model{confirm: "merge", review: r, reviewTree: tree0, reviewContract: true, runtimeDir: dir, now: time.Now}
		_, cmd := m.confirmReview(tea.KeyPressMsg{Code: tea.KeyEnter})
		msg := cmd().(controlResultMsg)
		if (msg.err == nil) != ok {
			t.Fatalf("merge allowed=%v err=%v", ok, msg.err)
		}
		file := filepath.Join(dir, "control.ndjson")
		if _, err := os.Stat(file); (err == nil) != ok {
			t.Fatal("unexpected control write", err)
		}
		if ok {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
		}
	}
	check(false, "missing")
	merge(false)
	put(path, "version=1\nallow=['other']\n")
	check(true, "failed")
	merge(false)
	config := "version=1\nallow=['valid']\n[[checks]]\nname='test'\nargv=['test','-f','valid']\ntimeout_seconds=5\n"
	put(path, config)
	check(false, "stale")
	w := NewWorkspace(Options{RuntimeDir: dir})
	w.width, w.height = 100, 30
	w.snapshot.PendingReviews = []loop.PendingReviewItem{r}
	w.openChecks()
	preview := func() tea.Cmd {
		t.Helper()
		cmd := w.checksKey("r")
		if cmd == nil {
			t.Fatal("no preview")
		}
		w.applyChecks(cmd().(verificationResult))
		if w.checks.mode != "preview" {
			t.Fatalf("missing preview %+v", w.checks)
		}
		if w.checksKey("enter") != nil {
			t.Fatal("enter should not run checks")
		}
		return w.checksKey("y")
	}
	cmd := preview()
	put(path, config+"# changed after preview\n")
	result := cmd().(verificationResult)
	if result.err == nil {
		t.Fatal("ran a changed contract")
	}
	w.applyChecks(result)
	put(path, config)
	result = preview()().(verificationResult)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyChecks(result)
	check(false, "passed")
	// Approval must survive changes made after the dialog was opened.
	put(filepath.Join(root, "local"), "pending")
	git(root, "add", "local")
	merge(false)
	if items, err := loop.ReadPendingReview(dir); err != nil || len(items) != 1 {
		t.Fatal("lost pending review", err)
	}
	git(root, "restore", "--staged", "local")
	merge(true)
	h := w.checksKey("h")
	w.applyChecks(h().(verificationResult))
	if w.checks.mode != "history" || len(w.checks.lines) < 4 {
		t.Fatal("missing history")
	}

	merge(true)
	broken, err := VerifyOrder(root, r.OrderID, false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	broken.Passed[2] = "unrelated"
	if err = acceptance.Save(path, broken); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyOrder(root, r.OrderID, false, io.Discard); err == nil {
		t.Fatal("accepted invalid check names")
	}
	merge(false)
	check(true, "passed")
	// Confirm the Team watch against a real Git candidate and real local command.
	t.Run("auto checks", func(t *testing.T) {
		item := r
		item.SessionID = "auto"
		raw, _ := json.Marshal(map[string]any{"items": []loop.PendingReviewItem{item}})
		put(filepath.Join(dir, "pending-review.json"), string(raw))
		defer pending()
		c, err := currentCandidate(root, item.OrderID)
		if err != nil {
			t.Fatal(err)
		}
		auto := watchedTeam(dir, item, c.id)
		auditTrees(dir, &auto.snapshot)
		auto.openChecks()
		auto.checksKey("A")
		if auto.checks.mode != "auto" || auto.watch != nil {
			t.Fatal(auto.checks.note)
		}
		auto.checksKey("y")
		if auto.watch != nil {
			t.Fatal("confirmed before reading")
		}
		auto.checksKey("G")
		auto.checksKey("y")
		if auto.watch == nil {
			t.Fatal("not enabled")
		}
		auto.checksKey("esc")
		cmd := auto.pollWatch()
		if cmd == nil {
			t.Fatal(auto.statusLine)
		}
		result := cmd().(verificationResult)
		if result.err != nil {
			t.Fatal(result.err)
		}
		auto.applyChecks(result)
		if auto.pollWatch() != nil {
			t.Fatal("repeated")
		}
		if e, err := VerifyOrder(root, item.OrderID, false, io.Discard); err != nil || e.State != "passed" || e.Session != "auto" {
			t.Fatal(e, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "control.ndjson")); !os.IsNotExist(err) {
			t.Fatal("unexpected merge")
		}
	})
	// Another verifier can finish between the dashboard poll and command execution.
	t.Run("auto respects newer evidence", func(t *testing.T) {
		defer pending()
		item := r
		item.SessionID = "concurrent"
		raw, err := json.Marshal(map[string]any{"items": []loop.PendingReviewItem{item}})
		if err != nil {
			t.Fatal(err)
		}
		put(filepath.Join(dir, "pending-review.json"), string(raw))
		c, err := currentCandidate(root, item.OrderID)
		if err != nil {
			t.Fatal(err)
		}
		for _, state := range []string{"failed", "running"} {
			auto := watchedTeam(dir, item, c.id)
			watch := auto.checkTargets()
			watch.digest = c.id.Contract
			auto.watch = &watch
			cmd := auto.pollWatch()
			if cmd == nil {
				t.Fatal("no scheduled check")
			}
			newer := acceptance.Evidence{Identity: c.id, At: time.Now().UTC(), State: state, Problem: "concurrent verifier"}
			if err := acceptance.Record(path, newer); err != nil {
				t.Fatal(err)
			}
			result := cmd().(verificationResult)
			auto.applyChecks(result)
			got, err := c.policy.Read(path, c.id)
			if err != nil || result.err == nil || got.State != state || !got.At.Equal(newer.At) || got.Problem != newer.Problem {
				t.Fatalf("auto replaced %s with %s, result=%v read=%v", state, got.State, result.err, err)
			}
		}
		// An explicit retry remains available after the other verifier finishes.
		if err := acceptance.Record(path, acceptance.Evidence{Identity: c.id, At: time.Now().UTC(), State: "failed"}); err != nil {
			t.Fatal(err)
		}
		if e, err := VerifyNext(root, item.OrderID, &c.id, io.Discard); err != nil || e.State != "passed" {
			t.Fatal(e, err)
		}
	})
	r.SessionID = "retry"
	pending()
	check(false, "stale")
	merge(false)
	check(true, "passed")
	put(filepath.Join(tree, "dirty"), "dirty")
	merge(false)
	if err = os.Remove(filepath.Join(tree, "dirty")); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "expected")
	put(marker, "ok")
	put(path, "version=1\n[[checks]]\nname='file exists'\nargv=['test','-f','"+marker+"']\ntimeout_seconds=5\n")
	check(true, "passed")
	if err = os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	check(true, "failed")
	merge(false)
	put(path, config)
	check(true, "passed")
	git(tree, "commit", "--allow-empty", "-qm", "new revision")
	check(false, "stale")
	merge(false)
	check(true, "passed")
	git(root, "commit", "--allow-empty", "-qm", "advance base")
	check(false, "stale")
	check(true, "passed")
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = requireVerification(root, r, tree0, true); err == nil {
		t.Fatal("removed contract allowed")
	}

	t.Setenv("HOME", t.TempDir())
	store, err := storeFor(dir)
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.add(root, workSpec{Goal: "verify", Scope: []string{"valid"}, Criteria: []string{"valid file"}, Worker: "codex", Reviewer: "claude", Attempts: 1, Minutes: 5})
	if err != nil {
		t.Fatal(err)
	}
	d.Phase = executing
	d.Scheduler = "123"
	if err = store.change(d, proposed); err != nil {
		t.Fatal(err)
	}
	x := &d.Steps[0]
	r.OrderID = x.Work.ID
	r.Provider = d.Ticket.Worker
	x.WorkSession = r.SessionID
	pending()
	_, trees = worktrees(root)
	tree0 = trees[0]
	check(true, "passed")
	merge(false)
	x.Work.Sent = true
	x.Review.Sent = true
	x.Review.Done = true
	x.Head = tree0.Head
	x.Verdict = verdict{Result: "pass", Head: "wrong"}
	if err = store.save(d); err != nil {
		t.Fatal(err)
	}
	merge(false)
	x.Verdict.Head = x.Head
	if err = store.save(d); err != nil {
		t.Fatal(err)
	}
	merge(false)
	x.ReviewSession = "independent"
	x.ReviewedBy = d.Ticket.Reviewer
	if err = store.save(d); err != nil {
		t.Fatal(err)
	}
	merge(true)
	put(filepath.Join(root, "valid"), "conflict\n")
	git(root, "add", "valid")
	git(root, "commit", "-qm", "conflicting base")
	check(true, "failed")
	merge(false)
}
