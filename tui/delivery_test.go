package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"lazynoodle/loop"
)

func TestDeliveryAgainstIntegrationBranch(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".noodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(path, v string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(cwd string, args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", cwd, "-c", "user.name=JetTest", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v %s %s", args, out, err)
		}
	}
	git(root, "init", "-qb", "main")
	put(filepath.Join(dir, "branch"), "main\n")
	put(filepath.Join(root, "tracked"), "one")
	git(root, "add", "tracked")
	git(root, "commit", "-qm", "baseline")
	name := "job-0-execute"
	tree := filepath.Join(root, ".worktrees", name)
	git(root, "worktree", "add", "-qb", name, tree)
	git(root, "worktree", "add", "-qb", "unrelated", filepath.Join(root, "outside"))
	scan := func(s Snapshot) Snapshot {
		t.Helper()
		auditTrees(dir, &s)
		if len(s.Trees) != 1 {
			t.Fatal(s.Trees)
		}
		return s
	}
	s := scan(Snapshot{})
	if s.Leftovers != 1 || s.Trees[0].audit.state() != "clean" {
		t.Fatal(s)
	}
	if err := checkReviewTree(dir, s.Trees[0]); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(tree, "file with space"), "new")
	if err := checkReviewTree(dir, s.Trees[0]); err == nil {
		t.Fatal("missed new untracked file")
	}
	put(filepath.Join(tree, "new\nfile"), "two")
	put(filepath.Join(tree, "tracked"), "changed")
	git(tree, "add", "tracked")
	put(filepath.Join(tree, "tracked"), "more changes")
	s = scan(Snapshot{})
	put(filepath.Join(tree, "file with space"), "new edit during confirmation")
	if err := checkReviewTree(dir, s.Trees[0]); err == nil {
		t.Fatal("accepted changes to dirty tree")
	}
	d := s.Trees[0].audit
	if d.Paths != [3]string{"tracked", "file with space", "new file"} {
		t.Fatal(d.Paths)
	}
	if d.Tracked != 1 || d.Untracked != 2 || d.state() != "dirty" || d.Ahead != 0 {
		t.Fatalf("%+v", d)
	}
	w := NewWorkspace(Options{RuntimeDir: dir})
	w.width, w.height = 107, 35
	w.snapshot = s
	w.snapshot.History.Records = []record{{ID: "job", Title: "任务", Tree: name, State: "done"}}
	w.switchTo(3)
	if !strings.Contains(w.screen(), "! 未提交") {
		t.Fatal(w.screen())
	}
	press12(&w, "w")
	if !w.leftovers || len(w.rows) != 1 || !strings.Contains(w.screen(), "未跟踪 2") {
		t.Fatal(w.screen())
	}
	if b, e := os.ReadFile(filepath.Join(tree, "tracked")); e != nil || string(b) != "more changes" {
		t.Fatal("file changed")
	}
	active := Snapshot{}
	active.Active = []Session{{WorktreeName: name}}
	if scan(active).Leftovers != 0 {
		t.Fatal("active tree marked leftover")
	}
	review := Snapshot{}
	review.PendingReviews = []loop.PendingReviewItem{{WorktreePath: tree}}
	if scan(review).Leftovers != 0 {
		t.Fatal("review tree marked leftover")
	}
	git(tree, "add", "-A")
	git(tree, "commit", "-qm", "deliver")
	if err := checkReviewTree(dir, s.Trees[0]); err == nil {
		t.Fatal("missed new commit")
	}
	// Same files under a different commit ID count only for display.
	git(root, "switch", "-qc", "equivalent")
	git(root, "cherry-pick", "-n", name)
	git(root, "commit", "-qm", "different message")
	put(filepath.Join(dir, "branch"), "equivalent\n")
	check := scan(Snapshot{})
	if check.Leftovers != 0 || check.Trees[0].audit.state() != "equivalent" || check.Trees[0].audit.Ahead == 0 {
		t.Fatal(check.Trees)
	}
	put(filepath.Join(dir, "branch"), "main\n")
	git(root, "switch", "-q", "main")
	git(root, "switch", "-qc", "other")
	git(root, "merge", "--ff-only", name)
	d = scan(Snapshot{}).Trees[0].audit
	if d.Ahead != 1 || d.state() != "ahead" || d.Base != "main" {
		t.Fatal(d)
	}
	if !strings.Contains(readPatch(root, tree), "more changes") {
		t.Fatal("diff ignored integration branch")
	}
	git(root, "switch", "-q", "main")
	git(root, "merge", "--ff-only", name)
	d = scan(Snapshot{}).Trees[0].audit
	if d.Ahead != 0 || d.state() != "clean" {
		t.Fatal(d)
	}
	put(filepath.Join(dir, "branch"), "missing")
	if scan(Snapshot{}).Unchecked != 1 {
		t.Fatal("unknown branch was treated as delivered")
	}
}

func TestDeliveryUnregisteredDirectory(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "-C", root, "init", "-q", "-b", "main").Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".worktrees", "orphan")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	var s Snapshot
	for i := 0; i < 2; i++ {
		auditTrees(filepath.Join(root, ".noodle"), &s)
		if s.Leftovers != 1 || s.Unchecked != 1 || s.Trees[0].audit.state() != "unchecked" {
			t.Fatal(s)
		}
	}
}
