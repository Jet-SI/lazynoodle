package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type hubKey struct {
	Root    string `json:"project"`
	Kind    string `json:"kind"`
	Order   string `json:"order,omitempty"`
	Session string `json:"session,omitempty"`
	Stage   int    `json:"stage,omitempty"`
}

type hubTask struct {
	hubKey
	Title    string `json:"-"`
	Provider string `json:"provider,omitempty"`
	State    string `json:"state"`
	Alert    bool   `json:"alert,omitempty"`
	detail   string
}

// External paths are display data only. Never add them to the picker or attachment list.
func (h *ProjectHub) ImportNeeds(path string) error {
	data, modified, err := LoadSnapshotFile(path)
	if err != nil {
		return err
	}
	invalid := errors.New(tr("需要 OpenFactory needs --json v1 快照", "Expected OpenFactory needs --json v1 snapshot"))
	var doc struct {
		Version int
		Needs   []struct{ Project, ID, Task, Asked, Kind string }
	}
	if json.Unmarshal(data, &doc) != nil || doc.Version != 1 || doc.Needs == nil {
		return invalid
	}
	var tasks []hubTask
	for _, n := range doc.Needs {
		if one(n.Project) == "" || one(n.ID) == "" {
			return invalid
		}
		tasks = append(tasks, hubTask{hubKey: hubKey{one(n.Project), "openfactory", one(n.ID), "", 0}, Title: one(n.Task), State: one(n.Kind), detail: one(n.Asked), Alert: n.Kind == "stuck"})
	}
	h.imports.needs = path
	h.imports.needsTime = modified
	h.external = tasks
	h.tab = 2
	h.move(0)
	return nil
}

// WriteJSON probes once, with the same concurrency ceiling as the interactive picker.
// Omit task text, action output, prompts and review bodies.
func (h *ProjectHub) WriteJSON(out io.Writer) error {
	type project struct {
		Root    string `json:"project"`
		Offline bool   `json:"offline"`
		State   string `json:"state"`
		Reviews int    `json:"reviews"`
		Alerts  int    `json:"alerts"`
	}
	report := struct {
		Version  int       `json:"version"`
		Projects []project `json:"projects"`
		Tasks    []hubTask `json:"tasks"`
	}{1, []project{}, []hubTask{}}
	items := make([]projectSummary, len(h.picker.items))
	var group sync.WaitGroup
	for worker := 0; worker < min(4, len(items)); worker++ {
		group.Go(func() {
			for i := worker; i < len(items); i += 4 {
				items[i] = probeProject(h.picker.items[i].Root)
			}
		})
	}
	group.Wait()
	for _, p := range items {
		report.Projects = append(report.Projects, project{p.Root, p.Offline, p.State, p.Reviews, p.Alerts})
		report.Tasks = append(report.Tasks, p.tasks...)
	}
	report.Tasks = append(report.Tasks, h.external...)
	return json.NewEncoder(out).Encode(report)
}

func (h *ProjectHub) tabs() string {
	labels := strings.Fields(tr("项目 工单 待办 执行者 用量", "Projects Jobs Needs Agents Usage"))
	gap := "  "
	if h.width < 50 {
		labels = strings.Fields(tr("项目 单 待办 人 用量", "Hub Job Todo AI Usage"))
		gap = " "
	}
	if h.resources == nil {
		labels = labels[:4]
	}
	for i, label := range labels {
		text := fmt.Sprintf("%d%s", i+1, label)
		labels[i] = muted.Render(text)
		if i == h.tab {
			labels[i] = blue.Render("[" + text + "]")
		}
	}
	return strings.Join(labels, gap)
}

func (h *ProjectHub) list() ([]hubTask, int) {
	var out []hubTask
	pos := -1
	if h.tab == 0 {
		return nil, pos
	}
	for _, p := range h.picker.items {
		if p.Loading || p.Offline {
			continue
		}
		for _, t := range p.tasks {
			if h.tab == 1 && t.Kind == "order" || h.tab == 2 && (t.Kind == "review" || t.Alert) || h.tab == 3 && t.Kind == "agent" {
				out = append(out, t)
			}
		}
	}
	if h.tab == 2 {
		out = append(out, h.external...)
	}
	for i, t := range out {
		if t.hubKey == h.cursor {
			pos = i
			break
		}
	}
	return out, pos
}
func (h *ProjectHub) move(i int) {
	rows, _ := h.list()
	h.cursor = hubKey{}
	if len(rows) > 0 {
		h.cursor = rows[max(0, min(i, len(rows)-1))].hubKey
	}
	h.offset = 0
}
func (h *ProjectHub) taskKey(key string) tea.Cmd {
	rows, i := h.list()
	switch key {
	case "j", "down":
		h.move(i + 1)
	case "k", "up":
		h.move(i - 1)
	case "home", "g":
		h.move(0)
	case "end", "G":
		h.move(len(rows) - 1)
	case "left":
		h.offset = max(0, h.offset-h.pathStep())
	case "right":
		if i >= 0 {
			h.offset = max(0, min(h.offset+h.pathStep(), ansi.StringWidth(one(rows[i].Root))-h.detailWidth()))
		}
	case "enter":
		if i < 0 {
			return nil
		}
		t := rows[i]
		if t.Kind == "openfactory" {
			h.notice = tr("只读快照", "Read-only snapshot")
			return nil
		}
		if configuredProject(t.Root) {
			h.selected = t.Root
			h.target = &HubTarget{t.hubKey}
			return tea.Quit
		}
	}
	return nil
}

func (h *ProjectHub) taskView() tea.View {
	rows, i := h.list()
	title := []string{"", tr("工单", "Jobs"), tr("待审与告警", "Reviews & alerts"), tr("活跃会话", "Active agents")}[h.tab]
	coverage := 0
	for _, p := range h.picker.items {
		if !p.Offline && !p.Loading {
			coverage++
		}
	}
	title = fmt.Sprintf("%s %d/%d", title, i+1, len(rows))
	if coverage < len(h.picker.items) {
		title += fmt.Sprintf(tr(" 在线%d/%d", " %d/%d up"), coverage, len(h.picker.items))
	}
	head := []string{blue.Render(title)}
	if h.tab == 2 && h.imports.needs != "" {
		head = append(head, h.imports.header(false, h.width))
	}
	row := func(j, w int) string {
		t := rows[j]
		badge := ansi.Strip(stateBadge(t.State))
		if t.Kind == "openfactory" {
			badge = "OF " + t.State
		}
		if t.Alert {
			badge = "!" + badge
		}
		name := one(filepath.Base(t.Root))
		text := strings.TrimSpace(t.Provider + " " + nonEmpty(t.Title, one(nonEmpty(t.Order, t.Session))))
		line := fill(badge, min(13, w/3)) + " " + fill(name, min(20, w/4)) + " " + text
		if j == i {
			line = selectedRow.Render(fill("›"+line, w))
		} else if t.Alert {
			line = warnStyle.Render(fill(line, w))
		}
		return line
	}
	var details []string
	add := func(s string) { details = append(details, s) }
	if i < 0 {
		if len(rows) > 0 || h.cursor != (hubKey{}) {
			add(tr("目标已变化，↑↓ 重新选择", "Changed. Reselect with ↑↓"))
		} else if h.picker.pending > 0 {
			add(tr("读取中", "Loading"))
		} else {
			add(tr("在线项目中暂无记录", "No items in online projects"))
		}
	} else {
		t := rows[i]
		add(blue.Render(nonEmpty(t.Title, t.Provider)))
		add(nonEmpty(t.detail, stateBadge(t.State)))
		add(h.pathLine(t.Root))
		if h.notice != "" {
			add(h.notice)
		} else if t.Kind == "openfactory" {
			add("OpenFactory · " + tr("快照 ", "snapshot ") + t.Order)
		} else {
			add(tr("Enter 仅打开可信项目", "Enter only if trusted"))
		}
	}
	footer := tr("↑↓ 选 ←→ 路径 r 刷新 q 退", "↑↓ Pick ←→ Path r Sync q End")
	if h.width >= 48 {
		footer = tr("↑↓ 选择  ←→ 路径  Enter 打开  r 刷新  q 退出", "↑↓ Pick  ←→ Path  Enter Open  r Refresh  q Quit")
	}
	return h.columns(head, len(rows), i, row, details, footer)
}

// HubTarget is consumed once, after the first successful scheduler snapshot.
type HubTarget struct{ key hubKey }

func (h *ProjectHub) Target() *HubTarget { return h.target }

func (w *Workspace) focusTarget() {
	if w.HubTarget == nil {
		return
	}
	key := w.HubTarget.key
	w.HubTarget = nil
	if key.Root != filepath.Dir(w.runtimeDir) {
		return
	}
	page, tab := 1, 0
	switch key.Kind {
	case "review":
		page = 2
	case "agent":
		tab = 1
	case "order":
		w.graph.withHistory = true
	default:
		return
	}
	w.tabs[page], w.query[page] = tab, ""
	w.switchTo(page)
	for i, r := range w.rows {
		match := false
		switch key.Kind {
		case "review":
			if r.review >= 0 && r.review < len(w.snapshot.PendingReviews) {
				review := w.snapshot.PendingReviews[r.review]
				match = key.Order != "" && review.OrderID == key.Order && review.SessionID == key.Session && review.StageIndex == key.Stage
			}
		case "agent":
			match = key.Session != "" && r.ID == key.Session
		case "order":
			match = key.Order != "" && r.queue >= 0 && r.Order == key.Order
		}
		if match {
			w.choose(i)
			return
		}
	}
	w.switchTo(4)
	w.statusLine = tr("目标已变化，请重新选择", "Target changed. Please reselect.")
}
