package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var managedName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]*-[0-9]+-(execute|review|plan|reflect)$")

func cleanMerged(root string, apply bool) error {
	return cleanTasks(root, apply, false)
}
func cleanTasks(root string, apply, branches bool) error {
	git := func(dir string, args ...string) (string, error) {
		b, e := exec.Command("git", append([]string{"-C", dir, "--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)...).Output()
		return strings.TrimSpace(string(b)), e
	}
	dir := filepath.Join(root, ".worktrees")
	if real, e := filepath.EvalSymlinks(dir); e != nil || real != dir {
		return fmt.Errorf("expected a local .worktrees directory")
	}
	lock, err := os.OpenFile(filepath.Join(root, ".noodle", "noodle.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("stop Noodle before cleanup: %w", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".noodle", "orders-next.json")); !os.IsNotExist(err) {
		return fmt.Errorf("pending orders, refusing cleanup")
	}
	base, err := git(root, "symbolic-ref", "--short", "HEAD")
	if err != nil || (base != "main" && base != "master") {
		return fmt.Errorf("checkout main or master before cleanup")
	}
	for _, name := range []string{"orders.json", "pending-review.json"} {
		if err := emptyQueue(root, name); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || !managedName.MatchString(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		branch, err := git(path, "symbolic-ref", "--short", "HEAD")
		if err != nil || branch != e.Name() {
			continue
		}
		if _, err = git(root, "merge-base", "--is-ancestor", "refs/heads/"+branch, "HEAD"); err != nil {
			continue
		}
		common, err := git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return err
		}
		other, err := git(path, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil || common != other {
			continue
		}
		top, err := git(path, "rev-parse", "--show-toplevel")
		if err != nil || top != path {
			continue
		}
		status, err := git(path, "status", "--porcelain", "--ignored", "--untracked-files=all")
		if err != nil || status != "" {
			continue
		}
		if apply {
			if _, err := git(root, "worktree", "remove", "--", path); err != nil {
				return fmt.Errorf("cannot remove %s: %w", path, err)
			}
			fmt.Println("Removed", path)
			if branches {
				if _, err := git(root, "merge-base", "--is-ancestor", "refs/heads/"+branch, "HEAD"); err != nil {
					return fmt.Errorf("branch changed, retained %s", branch)
				}
				if _, err := git(root, "branch", "-d", "--", branch); err != nil {
					return fmt.Errorf("worktree removed but branch retained %s: %w", branch, err)
				}
				fmt.Println("Deleted merged branch", branch)
			}
		} else {
			fmt.Println("Eligible", path)
			if branches {
				fmt.Println("Eligible branch", branch)
			}
		}
	}
	return nil
}

func emptyQueue(root, name string) error {
	b, e := os.ReadFile(filepath.Join(root, ".noodle", name))
	if e != nil {
		return e
	}
	var doc map[string]json.RawMessage
	key := "orders"
	if name == "pending-review.json" {
		key = "items"
	}
	if json.Unmarshal(b, &doc) != nil || string(doc[key]) != "[]" {
		return fmt.Errorf("expected empty %s", name)
	}
	return nil
}
