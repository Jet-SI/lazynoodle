package tui

import "strings"

// Only display evidence from the existing snapshot. A matching branch prefix
// alone does not establish which session produced the changes.
func (s Snapshot) recoveryPreview(order, session string) string {
	found := s.failedTree(order, session)
	if found == nil {
		return tr("现场未核实，请先检查原工作树。", "Worktree unverified. Inspect the original before retrying.")
	}
	d := found.audit
	out := []string{tr("原工作树 · ", "Original tree · ") + one(found.Name) + " @ " + one(found.Head[:min(len(found.Head), 10)]), d.detail()}
	for _, path := range d.Paths {
		if p := one(path); p != "" {
			out = append(out, "  "+p)
		}
	}
	if d.dirty() || d.Ahead > 0 || d.Conflict {
		out = append(out, tr("先核对原有成果，重试不会自动复制文件或提交。", "Inspect prior work. Retry does not copy files or commits."))
	}
	return strings.Join(out, "\n")
}

func (s Snapshot) failedTree(order, session string) *gitTree {
	r, ok := s.History.Index[session]
	e := s.History.events.terminal[order]
	if !ok || session == "" || order == "" || !e.failed || e.session != session || r.ID != session || r.Order != order || r.Tree != order+"-0-execute" || s.AuditError != "" {
		return nil
	}
	var found *gitTree
	for i := range s.Trees {
		t := &s.Trees[i]
		if t.Name != r.Tree {
			continue
		}
		if found != nil || t.Head == "" || t.audit.Base == "" || t.audit.Problem != "" || t.audit.Owner != "" {
			return nil
		}
		found = t
	}
	return found
}
