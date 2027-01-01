package tui

import (
	"bytes"
	tea "charm.land/bubbletea/v2"
	"context"
	"errors"
	"fmt"
	"lazynoodle/internal/checkout"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type gitTree struct {
	Name, Path, Branch, Head string
	audit                    delivery
}
type patchMsg struct {
	seq  int
	body string
}
type boundedOutput struct {
	bytes.Buffer
	limit int
	cut   bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if n > b.limit-b.Len() {
		b.cut = true
		p = p[:b.limit-b.Len()]
	}
	b.Buffer.Write(p)
	return n, nil
}

var errGitTruncated = errors.New("git output truncated")

func readGit(ctx context.Context, root string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.quotePath=false", "-C", root}, args...)...)
	cmd.Env = append(checkout.Environment(), "GIT_TERMINAL_PROMPT=0")
	b := &boundedOutput{limit: 384 << 10}
	cmd.Stdout = b
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if b.cut {
		return b.String(), errGitTruncated
	}
	return b.String(), nil
}
func worktrees(root string) (string, []gitTree) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	raw, err := readGit(ctx, root, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", nil
	}
	var list []gitTree
	root, _ = filepath.Abs(root)
	if real, e := filepath.EvalSymlinks(root); e == nil {
		root = real
	}
	branch := ""
	if raw != "" && !strings.HasSuffix(raw, "\x00") {
		return "", nil
	}
	for _, block := range strings.Split(raw, "\x00\x00") {
		var t gitTree
		for _, line := range strings.Split(block, "\x00") {
			k, v, _ := strings.Cut(line, " ")
			switch k {
			case "worktree":
				t.Path = v
				t.Name = filepath.Base(v)
			case "HEAD":
				t.Head = v
			case "branch":
				t.Branch = strings.TrimPrefix(v, "refs/heads/")
			}
		}
		if t.Path == root {
			branch = nonEmpty(t.Branch, "detached")
			continue
		}
		if filepath.Dir(t.Path) == filepath.Join(root, ".worktrees") {
			list = append(list, t)
		}
	}
	return branch, list
}
func readPatch(root, path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	_, trees := worktrees(root)
	found := false
	for _, t := range trees {
		if t.Path == path {
			found = true
		}
	}
	if !found {
		return tr("工作树已移除或不属于本项目，无法查看差异。", "Diff unavailable. The worktree was removed or belongs to another project.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, base := integration(ctx, root)
	if base == "" {
		return tr("无法确定集成分支 HEAD", "Cannot resolve the integration branch HEAD")
	}
	head := strings.TrimSpace(base)
	var out strings.Builder
	for _, part := range []struct {
		title string
		args  []string
	}{
		{tr("待合并提交", "Unmerged commits"), []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--stat", "-p", head + "...HEAD", "--"}},
		{tr("未提交变更（含暂存）", "Uncommitted changes (including staged changes)"), []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--stat", "-p", "HEAD", "--"}},
		{tr("未跟踪文件（仅文件名）", "Untracked files (names only)"), []string{"ls-files", "--others", "--exclude-standard", "--"}},
	} {
		v, err := readGit(ctx, path, part.args...)
		if err == errGitTruncated {
			v += tr("\n… 输出已截断", "\n… Output truncated")
		} else if err != nil {
			v = tr("读取失败，请检查工作树状态或重试", "Read failed. Check the worktree or try again.")
		}
		if v != "" {
			fmt.Fprintf(&out, "◆ %s\n%s\n", part.title, plain(v))
		}
	}
	return nonEmpty(out.String(), tr("未发现相对集成分支的变更", "No changes relative to the integration branch"))
}
func (w *Workspace) openPatch() tea.Cmd {
	if len(w.rows) == 0 {
		return nil
	}
	r := w.rows[w.pos]
	path := r.path
	if r.review >= 0 {
		path = w.snapshot.PendingReviews[r.review].WorktreePath
	}
	if path == "" {
		w.statusPending, w.steerFailed = false, false
		w.statusLine = tr("所选任务没有可用工作树", "No worktree available for the selected task")
		return nil
	}
	root := filepath.Dir(w.runtimeDir)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	w.patchSeq++
	seq := w.patchSeq
	w.patchTitle = one(filepath.Base(path))
	w.patch = tr("正在读取 Git 差异…", "Loading Git diff…")
	w.scroll = 0
	w.focus = true
	w.logs = false
	w.detailSession = ""
	return func() tea.Msg { return patchMsg{seq, readPatch(root, path)} }
}
func (w *Workspace) closePatch() {
	w.dev = devState{}
	w.patchSeq++
	w.patch = ""
	w.patchTitle = ""
	w.focus = false
	w.zoom = false
	w.scroll = 0
}
func patchLines(body string, width int) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		style := muted
		switch {
		case strings.HasPrefix(line, "diff --git"), strings.HasPrefix(line, "◆ "):
			style = titleStyle
		case strings.HasPrefix(line, "@@"):
			style = blue
		case strings.HasPrefix(line, "+"):
			style = successStyle
		case strings.HasPrefix(line, "-"):
			style = errorStyle
		}
		for _, s := range reportWrap(line, width) {
			out = append(out, style.Render(s))
		}
	}
	return out
}
