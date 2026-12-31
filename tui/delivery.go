package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Execution, recorded review decisions, and the current Git state are independent.
type delivery struct {
	Base, Problem, Owner      string
	Ahead, Tracked, Untracked int
	Conflict                  bool
}

func (d delivery) dirty() bool { return d.Tracked+d.Untracked > 0 }
func (d delivery) state() string {
	switch {
	case d.Conflict:
		return "conflict"
	case d.dirty():
		return "dirty"
	case d.Problem != "":
		return "unchecked"
	case d.Ahead > 0:
		return "ahead"
	default:
		return "clean"
	}
}
func (d delivery) detail() string {
	if d.Base == "" {
		return ""
	}
	lines := []string{fmt.Sprintf("Git · %s · 已跟踪修改 %d · 未跟踪 %d", one(d.Base), d.Tracked, d.Untracked)}
	if d.Problem != "" {
		if !d.dirty() {
			lines = nil
		}
		lines = append(lines, "核验不完整 · "+d.Problem)
	} else if d.Ahead > 0 {
		lines = append(lines, fmt.Sprintf("%d 个提交尚未进入 %s 的提交历史", d.Ahead, one(d.Base)))
	} else {
		lines = append(lines, "无独有提交")
	}
	if d.Conflict {
		lines = append(lines, "存在未解决的冲突")
	}
	if d.dirty() {
		lines = append(lines, "未提交内容不包含在分支合并中")
	}
	if d.Owner != "" {
		lines = append(lines, d.Owner)
	}
	return strings.Join(lines, "\n")
}
func integration(ctx context.Context, root string) (string, string) {
	ref, name := "HEAD", "HEAD"
	b, err := os.ReadFile(filepath.Join(root, ".noodle", "branch"))
	if err == nil {
		name = strings.TrimSpace(string(b))
		if name == "" || strings.ContainsAny(name, "~^:?*[\\ \n\r\t") || strings.Contains(name, "..") || strings.Contains(name, "@{") {
			return "集成分支", ""
		}
		ref = "refs/heads/" + name
	} else if !os.IsNotExist(err) {
		return "集成分支", ""
	}
	hash, err := readGit(ctx, root, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return name, ""
	}
	return name, strings.TrimSpace(hash)
}
func inspectTree(ctx context.Context, t gitTree, base, hash string) delivery {
	d := delivery{Base: base}
	if info, err := os.Lstat(t.Path); err != nil || !info.IsDir() {
		d.Problem = "工作树目录缺失或不可用"
		return d
	}
	if info, err := os.Lstat(filepath.Join(t.Path, ".git")); err != nil || !info.Mode().IsRegular() {
		d.Problem = "工作树元数据不可用"
		return d
	}
	raw, err := readGit(ctx, t.Path, "status", "--porcelain=v1", "--no-renames", "--untracked-files=all", "-z")
	if err != nil || raw != "" && !strings.HasSuffix(raw, "\x00") {
		d.Problem = "文件状态读取失败或输出过大"
		return d
	}
	for _, line := range strings.Split(raw, "\x00") {
		if len(line) < 3 {
			continue
		}
		switch line[:2] {
		case "??":
			d.Untracked++
		case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
			d.Conflict = true
			d.Tracked++
		default:
			d.Tracked++
		}
	}
	if hash == "" {
		d.Problem = "集成分支不可用"
		return d
	}
	value, e := readGit(ctx, t.Path, "rev-list", "--count", hash+"..HEAD", "--")
	n, parse := strconv.Atoi(strings.TrimSpace(value))
	if e != nil || parse != nil {
		d.Problem = "无法核对提交历史"
		return d
	}
	d.Ahead = n
	return d
}
func auditTrees(dir string, s *Snapshot) {
	s.AuditError = ""
	s.Leftovers = 0
	s.Unchecked = 0
	root := filepath.Dir(dir)
	s.Branch, s.Trees = worktrees(root)
	if s.Branch == "" {
		s.AuditError = "Git 工作树列表不可用"
		return
	}
	// Leftover directories can survive git worktree prune. Never run Git inside unregistered entries.
	registered := map[string]bool{}
	for _, t := range s.Trees {
		registered[t.Name] = true
	}
	parent := filepath.Join(root, ".worktrees")
	if info, e := os.Lstat(parent); e == nil && info.IsDir() {
		entries, err := os.ReadDir(parent)
		if err != nil {
			s.AuditError = "工作树目录不可读"
		}
		for _, entry := range entries {
			if entry.IsDir() && !registered[entry.Name()] {
				s.Trees = append(s.Trees, gitTree{Name: entry.Name(), Path: filepath.Join(parent, entry.Name())})
			}
		}
	}
	if len(s.Trees) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	base, hash := integration(ctx, root)
	owners := map[string]string{}
	for _, a := range s.Active {
		owners[a.WorktreeName] = "运行中"
	}
	for _, p := range s.PendingReviews {
		owners[p.WorktreeName] = "待审核"
		owners[filepath.Base(p.WorktreePath)] = "待审核"
	}
	for _, order := range s.Orders {
		for i, stage := range order.Stages {
			if order.Status == "failed" || order.Status == "cancelled" || order.Status == "completed" {
				continue
			}
			key := fmt.Sprintf("%s-%d-%s", order.ID, i, nonEmpty(stage.TaskKey, stage.Skill))
			if owners[key] == "" {
				owners[key] = "工单占用"
			}
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < min(3, len(s.Trees)); i++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for j := offset; j < len(s.Trees); j += 3 {
				t := &s.Trees[j]
				if registered[t.Name] {
					t.audit = inspectTree(ctx, *t, base, hash)
				} else {
					t.audit = delivery{Base: base, Problem: "目录未在 Git 注册，未读取其中内容"}
				}
				t.audit.Owner = owners[t.Name]
			}
		}(i)
	}
	wg.Wait()
	for _, t := range s.Trees {
		if t.audit.Owner == "" {
			s.Leftovers++
		}
		if t.audit.Problem != "" {
			s.Unchecked++
		}
	}
}
func (s Snapshot) auditLabel() string {
	if s.AuditError != "" {
		return s.AuditError
	}
	note := fmt.Sprintf("工作树 %d · 遗留候选 %d", len(s.Trees), s.Leftovers)
	if s.Unchecked > 0 {
		note += fmt.Sprintf(" · 未核验 %d", s.Unchecked)
	}
	return note
}
func (r row) badge() string {
	if r.audit.Base != "" && (r.State == "tree" || r.State == "completed" || r.State == "done" || r.State == "merged") {
		switch r.audit.state() {
		case "conflict":
			return errorStyle.Render("! 冲突")
		case "dirty":
			return warnStyle.Render("! 未提交")
		case "unchecked":
			return muted.Render("? 待核")
		case "ahead":
			return warnStyle.Render("↑ 未合")
		case "clean":
			if r.State == "tree" {
				return muted.Render("· 干净")
			}
			if r.Decision == "" {
				return muted.Render("· 无差异")
			}
		}
	}
	if r.Decision == "merged" && r.State != "failed" {
		return stateBadge("merged")
	}
	if r.Decision == "rejected" {
		return stateBadge("rejected")
	}
	if r.State == "done" || r.State == "completed" {
		return muted.Render("· 结束")
	}
	return stateBadge(r.State)
}
