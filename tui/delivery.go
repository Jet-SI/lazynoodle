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
	Paths                     [3]string
	Conflict, Equivalent      bool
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
	case d.Equivalent:
		return "equivalent"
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
	lines := []string{fmt.Sprintf(tr("Git · %s · 已跟踪修改 %d · 未跟踪 %d", "Git · %s · Tracked changes %d · Untracked %d"), one(d.Base), d.Tracked, d.Untracked)}
	if d.Problem != "" {
		if !d.dirty() {
			lines = nil
		}
		lines = append(lines, tr("核验不完整 · ", "Incomplete check · ")+d.Problem)
	} else if d.Equivalent {
		lines = append(lines, tr("此提交的完整文件树已在集成分支历史中出现，提交编号不同。", "An identical tree exists in integration history under a different commit."))
	} else if d.Ahead > 0 {
		lines = append(lines, fmt.Sprintf(tr("%d 个提交尚未进入 %s 的提交历史", "Commits ahead of %[2]s: %[1]d"), d.Ahead, one(d.Base)))
	} else {
		lines = append(lines, tr("无独有提交", "No unique commits"))
	}
	if d.Conflict {
		lines = append(lines, tr("存在未解决的冲突", "Unresolved conflicts"))
	}
	if d.dirty() {
		lines = append(lines, tr("未提交内容不包含在分支合并中", "Merging the branch excludes uncommitted changes"))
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
			return tr("集成分支", "Integration branch"), ""
		}
		ref = "refs/heads/" + name
	} else if !os.IsNotExist(err) {
		return tr("集成分支", "Integration branch"), ""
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
		d.Problem = tr("工作树目录缺失或不可用", "Worktree directory missing or unavailable")
		return d
	}
	if info, err := os.Lstat(filepath.Join(t.Path, ".git")); err != nil || !info.Mode().IsRegular() {
		d.Problem = tr("工作树元数据不可用", "Worktree metadata unavailable")
		return d
	}
	raw, err := readGit(ctx, t.Path, "status", "--porcelain=v1", "--no-renames", "--untracked-files=all", "-z")
	if err != nil || raw != "" && !strings.HasSuffix(raw, "\x00") {
		d.Problem = tr("文件状态读取失败或输出过大", "Could not read file status or output was too large")
		return d
	}
	for _, line := range strings.Split(raw, "\x00") {
		if len(line) < 3 {
			continue
		}
		if n := d.Tracked + d.Untracked; n < len(d.Paths) {
			d.Paths[n] = one(line[3:])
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
		d.Problem = tr("集成分支不可用", "Integration branch unavailable")
		return d
	}
	value, e := readGit(ctx, t.Path, "rev-list", "--count", hash+"..HEAD", "--")
	n, parse := strconv.Atoi(strings.TrimSpace(value))
	if e != nil || parse != nil {
		d.Problem = tr("无法核对提交历史", "Could not verify commit history")
		return d
	}
	d.Ahead = n
	return d
}
func auditTrees(dir string, s *Snapshot) {
	s.AuditError = ""
	s.evidence = nil
	var ref, commit string
	defer func() { s.loadEvidence(filepath.Dir(dir), ref, commit) }()
	s.Leftovers = 0
	s.Unchecked = 0
	root := filepath.Dir(dir)
	s.mergeBlock = ""
	if len(s.PendingReviews) > 0 {
		s.mergeBlock = rootMergeBlock(root)
	}
	s.Branch, s.Trees = worktrees(root)
	if s.Branch == "" {
		s.AuditError = tr("Git 工作树列表不可用", "Git worktree list unavailable")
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
			s.AuditError = tr("工作树目录不可读", "Cannot read worktree directory")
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
	ref, commit = base, hash
	owners := map[string]string{}
	for _, a := range s.Active {
		owners[a.WorktreeName] = tr("运行中", "Running")
	}
	for _, p := range s.PendingReviews {
		owners[p.WorktreeName] = tr("待审核", "Pending review")
		owners[filepath.Base(p.WorktreePath)] = tr("待审核", "Pending review")
	}
	for _, order := range s.Orders {
		for i, stage := range order.Stages {
			if order.Status == "failed" || order.Status == "cancelled" || order.Status == "completed" {
				continue
			}
			key := fmt.Sprintf("%s-%d-%s", order.ID, i, nonEmpty(stage.TaskKey, stage.Skill))
			if owners[key] == "" {
				owners[key] = tr("工单占用", "In use by an order")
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
					t.audit = delivery{Base: base, Problem: tr("目录未在 Git 注册，未读取其中内容", "Directory not registered with Git. Contents skipped.")}
				}
				t.audit.Owner = owners[t.Name]
			}
		}(i)
	}
	wg.Wait()
	// Compare full Git tree IDs, never patch similarity. This is display-only:
	// ancestry and the deletion rules remain unchanged.
	candidates := map[string][]int{}
	for i, t := range s.Trees {
		if t.audit.Owner == "" && t.audit.state() == "ahead" && t.Head != "" {
			candidates[t.Head] = append(candidates[t.Head], i)
		}
	}
	if len(candidates) > 0 {
		history, e := readGit(ctx, root, "log", "-4096", "--format=%T", hash, "--")
		if e == nil {
			trees := map[string]bool{}
			for _, id := range strings.Fields(history) {
				trees[id] = true
			}
			for head, indices := range candidates {
				tree, err := readGit(ctx, root, "rev-parse", "--verify", head+"^{tree}")
				if err == nil && trees[strings.TrimSpace(tree)] {
					for _, i := range indices {
						s.Trees[i].audit.Equivalent = true
					}
				}
			}
		}
	}
	for _, t := range s.Trees {
		if t.audit.Owner == "" && !t.audit.Equivalent {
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
	note := fmt.Sprintf(tr("工作树 %d · 遗留候选 %d", "Worktrees %d · Possible leftovers %d"), len(s.Trees), s.Leftovers)
	if s.Unchecked > 0 {
		note += fmt.Sprintf(tr(" · 未核验 %d", " · Unchecked %d"), s.Unchecked)
	}
	return note
}
func (r row) badge() string {
	if r.alert.level > 0 {
		return r.alert.badge()
	}
	if r.audit.Base != "" && (r.State == "tree" || r.State == "completed" || r.State == "done" || r.State == "merged") {
		switch r.audit.state() {
		case "conflict":
			return errorStyle.Render(tr("! 冲突", "! Conflict"))
		case "dirty":
			return warnStyle.Render(tr("! 未提交", "! Uncommitted"))
		case "unchecked":
			return muted.Render(tr("? 待核", "? Unchecked"))
		case "equivalent":
			return muted.Render(tr("≋ 已收录", "≋ In history"))
		case "ahead":
			return warnStyle.Render(tr("↑ 未合", "↑ Unmerged"))
		case "clean":
			if r.State == "tree" {
				return muted.Render(tr("· 干净", "· Clean"))
			}
			if r.Decision == "" {
				return muted.Render(tr("· 无差异", "· No changes"))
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
		return muted.Render(tr("· 结束", "· Done"))
	}
	return stateBadge(r.State)
}

// Recheck the registered tree immediately before sending a review decision.
// The scheduler owns the final merge; its API has no expected-HEAD field.
func checkReviewTree(dir string, expected gitTree) error {
	if expected.Head == "" {
		return nil
	} // remote review without a local Git tree
	_, trees := worktrees(filepath.Dir(dir))
	for _, tree := range trees {
		if tree.Name != expected.Name || tree.Path != expected.Path {
			continue
		}
		if tree.Head != expected.Head || tree.Branch != expected.Branch {
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		defer cancel()
		raw, err := readGit(ctx, tree.Path, "status", "--porcelain=v1", "--no-renames", "--untracked-files=all", "-z")
		if err != nil || raw != "" {
			break
		}
		return nil
	}
	return fmt.Errorf("%s", tr("工作树已变化或不可用，请重新检查差异", "Worktree changed or unavailable. Check the diff again."))
}
