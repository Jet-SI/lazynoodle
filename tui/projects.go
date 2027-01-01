package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/BurntSushi/toml"
)

type projectPicker struct {
	open                    bool
	pos, seq, next, pending int
	items                   []projectSummary
}

type projectResult struct {
	seq, index int
	item       projectSummary
}
type projectRefresh int

func projectCounts(root string, s Snapshot) projectSummary {
	item := projectSummary{Root: root, State: one(s.LoopState), Running: len(s.Active), Orders: len(s.Orders), Reviews: max(len(s.PendingReviews), s.PendingReviewCount)}
	attention := map[string]bool{}
	for _, id := range s.ActionNeeded {
		attention[id] = true
	}
	for _, o := range s.Orders {
		if o.Status == "failed" || o.Status == "blocked" {
			attention[o.ID] = true
		}
	}
	for _, r := range s.PendingReviews {
		delete(attention, r.OrderID)
	}
	delete(attention, "")
	item.Alerts = len(attention)
	for _, r := range s.PendingReviews {
		item.tasks = append(item.tasks, hubTask{hubKey: hubKey{root, "review", r.OrderID, r.SessionID, r.StageIndex}, Title: one(r.Title), Provider: one(r.Provider), State: "review"})
	}
	for _, o := range s.Orders {
		item.tasks = append(item.tasks, hubTask{hubKey: hubKey{root, "order", o.ID, "", 0}, Title: one(o.Title), State: one(o.Status), Alert: attention[o.ID]})
		delete(attention, o.ID)
	}
	for _, id := range s.ActionNeeded {
		if attention[id] {
			item.tasks = append(item.tasks, hubTask{hubKey: hubKey{root, "order", id, "", 0}, State: "action", Alert: true})
			delete(attention, id)
		}
	}
	now := time.Now()
	for _, a := range s.Active {
		reason := stallReason(a, now)
		if reason != "" {
			item.Alerts++
		}
		item.tasks = append(item.tasks, hubTask{hubKey: hubKey{root, "agent", "", a.ID, 0}, Title: one(nonEmpty(a.Title, a.DisplayName)), Provider: one(a.Provider), State: nonEmpty(one(a.Status), "active"), Alert: reason != "", detail: nonEmpty(reason, one(a.CurrentAction))})
	}
	return item
}

// CheckProjectTarget rechecks paths before attachment, including F6 switches.
func CheckProjectTarget(root string) error {
	dir := filepath.Join(root, ".noodle")
	if configuredProject(root) && projectDir(dir) {
		lock, err := os.Lstat(filepath.Join(dir, "noodle.lock"))
		if err == nil && lock.Mode().IsRegular() {
			return nil
		}
	}
	return fmt.Errorf(tr("项目或调度器不可用 %q", "Project or scheduler unavailable %q"), root)
}

func probeProject(root string) projectSummary {
	offline := projectSummary{Root: root, Offline: true}
	if CheckProjectTarget(root) != nil {
		return offline
	}
	var cfg struct{ Server struct{ Port int } }
	if _, err := toml.DecodeFile(filepath.Join(root, ".noodle.toml"), &cfg); err != nil || cfg.Server.Port < 0 || cfg.Server.Port > 65535 {
		return offline
	}
	c, err := localClient(filepath.Join(root, ".noodle"), cfg.Server.Port)
	if err != nil {
		return offline
	}
	s, err := c.snapshotOnly()
	if err != nil {
		return offline
	}
	return projectCounts(root, s)
}

// Avoid scanning worktrees or reading archives for inactive boards. Only
// schedule the next refresh once the preceding batch has drained.
func (w *Workspace) refreshProjects() tea.Cmd {
	p := &w.picker
	p.seq++
	p.pending, p.next = 0, 0
	if len(p.items) != len(w.ProjectRoots) {
		p.items = make([]projectSummary, len(w.ProjectRoots))
		for i, root := range w.ProjectRoots {
			p.items[i] = projectSummary{Root: root, Loading: true}
		}
	}
	for i, root := range w.ProjectRoots {
		if root == filepath.Dir(w.runtimeDir) {
			p.items[i] = projectCounts(root, w.snapshot)
			p.items[i].Current = true
			p.items[i].Offline = w.err != nil
		}
	}
	return p.probes()
}

func (p *projectPicker) probes() tea.Cmd {
	seq := p.seq
	var cmds []tea.Cmd
	for p.pending < 4 && p.next < len(p.items) {
		i := p.next
		p.next++
		if p.items[i].Current {
			continue
		}
		root := p.items[i].Root
		p.pending++
		cmds = append(cmds, func() tea.Msg { return projectResult{seq, i, probeProject(root)} })
	}
	if p.pending == 0 {
		return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return projectRefresh(seq) })
	}
	return tea.Batch(cmds...)
}

func (w *Workspace) applyProject(v projectResult) tea.Cmd {
	return w.picker.apply(v)
}

func (p *projectPicker) apply(v projectResult) tea.Cmd {
	if !p.open || p.seq != v.seq {
		return nil
	}
	v.item.Starred, v.item.Recent = p.items[v.index].Starred, p.items[v.index].Recent
	p.items[v.index] = v.item
	p.pending--
	return p.probes()
}

func (w *Workspace) projectKey(key string) tea.Cmd {
	p := &w.picker
	switch key {
	case "q", "esc", "f6", "ctrl+c":
		p.open = false
	case "j", "down":
		p.pos = min(p.pos+1, len(p.items)-1)
	case "k", "up":
		p.pos = max(p.pos-1, 0)
	case "g", "home":
		p.pos = 0
	case "G", "end":
		p.pos = len(p.items) - 1
	case "r":
		if p.pending == 0 {
			return w.refreshProjects()
		}
	case "enter":
		item := p.items[p.pos]
		if item.Current {
			p.open = false
			return nil
		}
		if !item.Offline && !item.Loading {
			w.NextProject = true
			w.TargetProject = item.Root
			return tea.Quit
		}
	}
	return nil
}

func (w Workspace) projectScreen() string {
	p := w.picker
	width := min(96, w.width-2)
	h := min(w.height-5, max(5, len(p.items)+3))
	lines := projectPickerLines(p.items, p.pos, width-2, h)
	title := tr(" F6 项目总览 ", " F6 Projects ")
	box := panelFrame(title, fmt.Sprintf("%d/%d", p.pos+1, len(p.items)), lines, width, h+2, true)
	w.picker.open = false
	return w.overlay(box, width, tr("j/k 选择  Enter 切换  Esc 返回  r 刷新", "j/k Select  Enter Switch  Esc Back  r Refresh"))
}
