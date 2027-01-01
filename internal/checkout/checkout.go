// Package checkout materializes a local commit without sharing the source index,
// worktree, refs, hooks or sparse-checkout settings.
package checkout

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Environment keeps inherited Git variables from redirecting a check to the caller's repository.
func Environment() []string {
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GIT_") && !strings.HasPrefix(entry, "PWD=") {
			env = append(env, entry)
		}
	}
	return append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1")
}

// With creates a private Git directory using the source object store as a read
// alternate. No worktree registration or changes to source Git config are needed.
func With(repo, head string, fn func(string) error) (err error) {
	if _, e := hex.DecodeString(head); e != nil || len(head) != 40 && len(head) != 64 {
		return errors.New("expected full commit ID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	git := func(dir string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.sparseCheckout=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = Environment()
		out, e := cmd.Output()
		if e != nil {
			return "", fmt.Errorf("isolated checkout: git %s: %w", args[0], e)
		}
		return strings.TrimSuffix(string(out), "\n"), nil
	}
	objects, e := git(repo, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if e != nil {
		return e
	}
	if !filepath.IsAbs(objects) || strings.ContainsAny(objects, "\r\n") {
		return errors.New("invalid object directory")
	}
	dir, e := os.MkdirTemp("", "lazynoodle-check-*")
	if e != nil {
		return e
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	format := "sha1"
	if len(head) == 64 {
		format = "sha256"
	}
	if _, e = git(dir, "init", "-q", "--template=", "--object-format="+format); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(dir, ".git", "objects", "info", "alternates"), []byte(objects+"\n"), 0600); e != nil {
		return e
	}
	if _, e = git(dir, "checkout", "--quiet", "--detach", head, "--"); e != nil {
		return e
	}
	return fn(dir)
}
