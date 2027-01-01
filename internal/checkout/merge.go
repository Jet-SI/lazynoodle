package checkout

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// WithMerge calls fn with the merged working tree and its Git tree ID.
// The directory and any new objects are private to the callback.
func WithMerge(repo, base, head string, fn func(dir, tree string) error) error {
	if !mergeObjectID(base) || !mergeObjectID(head) || len(base) != len(head) {
		return fmt.Errorf("merge requires full base and head commit IDs")
	}
	base, head = strings.ToLower(base), strings.ToLower(head)
	return With(repo, base, func(dir string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		git := func(args ...string) (string, error) {
			cmd := exec.CommandContext(ctx, "git", append([]string{
				"-c", "core.hooksPath=" + os.DevNull,
				"-c", "user.name=LazyNoodle",
				"-c", "user.email=checkout@example.invalid",
			}, args...)...)
			cmd.Dir = dir
			cmd.Env = append(Environment(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
			cmd.WaitDelay = time.Second
			var stderr strings.Builder
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if ctx.Err() != nil {
				return "", fmt.Errorf("git %s: %w", args[0], ctx.Err())
			}
			if err != nil {
				return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)+stderr.String()))
			}
			return strings.TrimSpace(string(out)), nil
		}

		// Reject abbreviated IDs in SHA-256 repositories and tags that peel to commits.
		ids, err := git("rev-parse", "HEAD", head+"^{commit}")
		if err != nil {
			return err
		}
		if ids != base+"\n"+head {
			return fmt.Errorf("base and head must identify commits directly")
		}
		// --no-ff keeps HEAD at base even when a fast-forward is possible.
		if _, err := git("merge", "--no-ff", "--no-commit", "--no-edit", "--", head); err != nil {
			return err
		}
		tree, err := git("write-tree")
		if err != nil {
			return err
		}
		if len(tree) != len(base) || !mergeObjectID(tree) {
			return fmt.Errorf("invalid merged tree ID %q", tree)
		}
		return fn(dir, tree)
	})
}

func mergeObjectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
