package checkout

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mergeTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "user.name=Test", "-c", "user.email=test@example.invalid",
	}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(Environment(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestWithMergeCandidate(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		fastForward, conflict bool
	}{
		{name: "diverged"},
		{name: "conflict", conflict: true},
		{name: "fast-forward", fastForward: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			git := func(args ...string) string {
				return mergeTestGit(t, repo, args...)
			}
			write := func(name, data string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(repo, name), []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			commit := func(name, data string) string {
				write(name, data)
				git("add", "--", name)
				git("commit", "-qm", data)
				return git("rev-parse", "HEAD")
			}
			git("init", "-q", "-b", "main")
			common := commit("shared", "original")
			base := common
			if tc.conflict {
				base = commit("shared", "base")
			} else if !tc.fastForward {
				base = commit("base", "base")
			}
			git("checkout", "-qb", "candidate", common)
			head := commit("shared", "head")
			headTree := git("rev-parse", "HEAD^{tree}")
			git("checkout", "-q", "main")
			write("shared", "staged")
			git("add", "shared")
			write("shared", "unstaged")
			write("local", "untracked")
			snapshot := func() string {
				return strings.Join([]string{
					git("symbolic-ref", "HEAD"), git("show-ref"),
					git("status", "--porcelain"), git("diff"), git("diff", "--cached"),
					git("cat-file", "--batch-all-objects", "--batch-check"),
				}, "\n")
			}
			before := snapshot()
			var called bool
			callbackErr := errors.New("callback error")
			err := WithMerge(repo, base, head, func(dir, tree string) error {
				called = true
				if tc.conflict {
					t.Fatal("callback invoked on conflict")
				}
				if got := mergeTestGit(t, dir, "write-tree"); got != tree {
					t.Fatalf("index tree %s, callback tree %s", got, tree)
				}
				if tc.fastForward && tree != headTree {
					t.Fatalf("fast-forward tree %s, want %s", tree, headTree)
				}
				want := map[string]string{"shared": "head"}
				if !tc.fastForward {
					want["base"] = "base"
				}
				for name, data := range want {
					got, err := os.ReadFile(filepath.Join(dir, name))
					if err != nil || string(got) != data {
						t.Fatalf("working file %s = %q, %v", name, got, err)
					}
					if got := mergeTestGit(t, dir, "show", tree+":"+name); got != data {
						t.Fatalf("tree file %s = %q, want %q", name, got, data)
					}
				}
				if _, err := os.Stat(filepath.Join(dir, "local")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unexpected local file status: %v", err)
				}
				if tc.fastForward {
					return callbackErr
				}
				return nil
			})
			if after := snapshot(); after != before {
				t.Errorf("source repository changed:\n%s\n->\n%s", before, after)
			}
			switch {
			case tc.conflict:
				if called || err == nil || !strings.Contains(err.Error(), "git merge") {
					t.Fatalf("expected merge failure without callback, got %v", err)
				}
			case tc.fastForward:
				if !called || !errors.Is(err, callbackErr) {
					t.Fatalf("expected callback error, got %v", err)
				}
			default:
				if !called || err != nil {
					t.Fatalf("called=%v, err=%v", called, err)
				}
			}
		})
	}
}

func TestWithMergeRejectsInvalidIDs(t *testing.T) {
	full := strings.Repeat("a", 40)
	for _, invalid := range []string{"HEAD", "--abort", full[:12], strings.Repeat("x", 40), full + "^"} {
		for _, pair := range [][2]string{{invalid, full}, {full, invalid}} {
			err := WithMerge(t.TempDir(), pair[0], pair[1], func(string, string) error {
				t.Fatal("callback invoked for invalid ID")
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "full base and head") {
				t.Errorf("expected ID validation error for %v, got %v", pair, err)
			}
		}
	}
}
