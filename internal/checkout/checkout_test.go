package checkout

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWithIsolatedCheckout(t *testing.T) {
	callbackErr := errors.New("acceptance failed")
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"callback error", callbackErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			repo := t.TempDir()
			git := func(dir string, args ...string) string {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = dir
				out, err := cmd.Output()
				if err != nil {
					if exit, ok := err.(*exec.ExitError); ok {
						t.Fatalf("git %v in %s: %v\n%s", args, dir, err, exit.Stderr)
					}
					t.Fatal(err)
				}
				return strings.TrimSpace(string(out))
			}
			write := func(dir, name, contents string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			check := func(dir, name, want string) {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || string(data) != want {
					t.Errorf("read %s in %s: got %q, %v, want %q", name, dir, data, err, want)
				}
			}
			absent := func(path string) {
				t.Helper()
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("expected %s to be absent, got %v", path, err)
				}
			}

			git(repo, "init", "-q")
			git(repo, "config", "user.name", "Checkout Test")
			git(repo, "config", "user.email", "checkout@example.invalid")
			write(repo, ".gitignore", "local.env\n")
			write(repo, "config", "committed")
			write(repo, "version", "requested")
			// A Git archive would silently omit this tracked file.
			write(repo, ".gitattributes", "fixture export-ignore\n")
			write(repo, "fixture", "required")
			git(repo, "add", ".")
			git(repo, "commit", "-qm", "requested snapshot")
			head := git(repo, "rev-parse", "HEAD")

			write(repo, "version", "latest")
			write(repo, "later", "new file")
			git(repo, "add", ".")
			git(repo, "commit", "-qm", "advance source HEAD")
			sourceHead := git(repo, "rev-parse", "HEAD")
			git(repo, "update-index", "--skip-worktree", "config")
			write(repo, "config", "local override")
			write(repo, "local.env", "ignored")
			write(repo, "version", "uncommitted")
			sourceStatus := git(repo, "status", "--porcelain=v1", "--branch")

			var checkoutDir string
			err := With(repo, head, func(dir string) error {
				if checkoutDir != "" {
					t.Fatal("callback invoked more than once")
				}
				abs, err := filepath.Abs(dir)
				if err != nil {
					t.Fatal(err)
				}
				checkoutDir = abs
				stat := func(path string) os.FileInfo {
					t.Helper()
					info, err := os.Stat(path)
					if err != nil {
						t.Fatal(err)
					}
					return info
				}
				if os.SameFile(stat(dir), stat(repo)) {
					t.Fatal("callback received the source directory")
				}
				if !os.SameFile(stat(dir), stat(git(dir, "rev-parse", "--show-toplevel"))) {
					t.Fatal("callback directory is not a Git worktree root")
				}
				if got := git(dir, "rev-parse", "HEAD"); got != head {
					t.Errorf("checkout HEAD = %s, want %s", got, head)
				}
				check(dir, ".gitignore", "local.env\n")
				check(dir, ".gitattributes", "fixture export-ignore\n")
				check(dir, "fixture", "required")
				check(dir, "config", "committed")
				check(dir, "version", "requested")
				absent(filepath.Join(dir, "local.env"))
				absent(filepath.Join(dir, "later"))
				write(dir, "config", "callback edit")
				write(dir, "local.env", "callback output")
				return tc.err
			})
			if !errors.Is(err, tc.err) {
				t.Errorf("With returned %v, want %v", err, tc.err)
			}
			if checkoutDir == "" {
				t.Fatal("callback never ran")
			}
			absent(checkoutDir)
			if got := git(repo, "rev-parse", "HEAD"); got != sourceHead {
				t.Errorf("source HEAD changed to %s, want %s", got, sourceHead)
			}
			if got := git(repo, "status", "--porcelain=v1", "--branch"); got != sourceStatus {
				t.Errorf("source status changed from %q to %q", sourceStatus, got)
			}
			if got := git(repo, "ls-files", "-t", "--", "config"); got != "S config" {
				t.Errorf("source lost skip-worktree flag: %q", got)
			}
			check(repo, "config", "local override")
			check(repo, "local.env", "ignored")
			check(repo, "version", "uncommitted")
			check(repo, "later", "new file")
		})
	}
}
