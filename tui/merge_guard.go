package tui

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// Match Noodle's assertRootClean. Untracked files alone do not block it.
// The dialog uses a snapshot, but the sender always checks again.
func rootMergeBlock(root string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, args := range [][]string{{"diff", "--quiet"}, {"diff", "--cached", "--quiet"}} {
		if _, err := readGit(ctx, root, args...); err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				return tr("主工作区有改动，请先提交或用 git stash 保存", "Commit or stash changes in the main checkout")
			}
			return tr("无法核验主工作区，请检查 Git", "Cannot verify main checkout. Check Git")
		}
	}
	return ""
}
