package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"lazynoodle/internal/acceptance"
	"lazynoodle/loop"
	"lazynoodle/tui"
)

func TestManualVerificationQueue(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := t.TempDir()
	dir := filepath.Join(root, ".noodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(cwd string, args ...string) {
		t.Helper()
		if b, err := exec.Command("git", append([]string{"-C", cwd, "-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(root, "init", "-qb", "main")
	git(root, "commit", "--allow-empty", "-qm", "base")
	var reviews []loop.PendingReviewItem
	for _, id := range []string{"a", "b"} {
		tree := filepath.Join(root, ".worktrees", id)
		git(root, "worktree", "add", "-qb", id, tree)
		write(filepath.Join(tree, id), "committed\n")
		git(tree, "add", id)
		git(tree, "commit", "-qm", "task")
		reviews = append(reviews, loop.PendingReviewItem{OrderID: id, WorktreeName: id, WorktreePath: tree, SessionID: "session-" + id})
	}
	pending := func() {
		data, err := json.Marshal(map[string]any{"items": reviews})
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(dir, "pending-review.json"), string(data))
	}
	pending()
	path, err := tui.ContractPath(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = acceptance.Init(path); err != nil {
		t.Fatal(err)
	}
	write(path, `version=1
[[checks]]
name="generate"
argv=["touch","scratch"]
timeout_seconds=5
[[checks]]
name="fresh"
argv=["sh","-c","test ! -f scratch && test -f a"]
timeout_seconds=5
`)
	var output bytes.Buffer
	if err = verifyQueue(root, &output); err != nil || strings.Count(output.String(), "missing") != 2 {
		t.Fatal(err, output.String())
	}
	if _, err = tui.VerifyNext(root, "b", nil, io.Discard); err == nil {
		t.Fatal("wrong queue head")
	}
	for range 2 {
		e, err := tui.VerifyNext(root, "a", nil, io.Discard)
		if err != nil || e.State != "passed" {
			t.Fatal(err, e)
		}
	}
	if _, err = os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Fatal("automatic merge")
	}
	git(root, "merge", "--ff-only", "a")
	reviews = reviews[1:]
	pending()
	history, err := acceptance.History(path, "a")
	if err != nil || len(history) != 1 || history[0].Finished.IsZero() {
		t.Fatal(err, history)
	}
	e, err := tui.VerifyNext(root, "b", nil, io.Discard)
	if err != nil || e.State != "passed" || e.CandidateTree == "" {
		t.Fatal(err, e)
	}
	if _, err = os.Stat(filepath.Join(reviews[0].WorktreePath, "a")); !os.IsNotExist(err) {
		t.Fatal("source changed")
	}
	merged := e.CandidateTree
	git(reviews[0].WorktreePath, "merge", "--no-edit", "main")
	e, err = tui.VerifyNext(root, "b", nil, io.Discard)
	if err != nil || e.State != "passed" {
		t.Fatal(err, e)
	}
	history, err = acceptance.History(path, "b")
	if err != nil || len(history) != 2 || history[0].State != "passed" || history[1].State != "passed" || e.CandidateTree != merged {
		t.Fatal(err, history)
	}
}
