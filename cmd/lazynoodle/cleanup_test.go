package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCleanMerged(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=Test", "-c", "user.email=ci@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
	}
	run("init", "-q", "-b", "main")
	run("commit", "-qm", "base", "--allow-empty")
	if err := os.Mkdir(filepath.Join(root, ".noodle"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		if err := os.WriteFile(filepath.Join(root, p), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(".noodle/orders.json", `{"orders":[]}`)
	write(".noodle/pending-review.json", `{"items":[]}`)
	for _, id := range []string{"clean", "dirty", "ahead"} {
		b := id + "-0-execute"
		run("worktree", "add", "-qb", b, ".worktrees/"+b)
	}
	write(".worktrees/dirty-0-execute/file", "keep")
	run("-C", ".worktrees/ahead-0-execute", "commit", "--allow-empty", "-qm", "ahead")
	run("worktree", "add", "-qb", "second-0-execute", ".worktrees/second-0-execute")
	if err := cleanTasks(root, false, true); err != nil {
		t.Fatal(err)
	}
	run("show-ref", "--verify", "refs/heads/second-0-execute")
	write(".worktrees/second-0-execute/hold", "hold")
	for _, apply := range []bool{false, true} {
		if err := cleanMerged(root, apply); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"clean", "dirty", "ahead"} {
			_, e := os.Stat(filepath.Join(root, ".worktrees", id+"-0-execute"))
			if os.IsNotExist(e) != (apply && id == "clean") {
				t.Fatal(id, e)
			}
		}
	}

	run("show-ref", "--verify", "refs/heads/clean-0-execute")
	if err := os.Remove(filepath.Join(root, ".worktrees/second-0-execute/hold")); err != nil {
		t.Fatal(err)
	}
	if err := cleanTasks(root, true, true); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", root, "show-ref", "--verify", "refs/heads/second-0-execute").Run(); err == nil {
		t.Fatal("merged branch still exists")
	}
	for _, name := range []string{"ahead", "dirty", "clean"} {
		run("show-ref", "--verify", "refs/heads/"+name+"-0-execute")
	}
}
