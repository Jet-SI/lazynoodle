package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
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

func readSnapshotFile(path string) ([]byte, error) {
	const limit = 8 << 20
	invalid := errors.New(tr("请选择最多 8 MiB 的普通文件", "Expected a regular file up to 8 MiB"))
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, invalid
	}
	return data, nil
}

// External paths are display data only. Never add them to the picker or attachment list.
func (h *ProjectHub) ImportNeeds(path string) error {
	data, err := readSnapshotFile(path)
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
	if h.resources != nil {
		return tr("1项目 2单 3待办 4人 5用量", "1Hub 2Job 3Todo 4AI 5Usage")
	}
	return tr("1项目 2任务 3待办 4执行者", "1Hub 2Jobs 3Needs 4Agents")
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
		h.offset = max(0, h.offset-h.width/2)
	case "right":
		if i >= 0 {
			h.offset = max(0, min(h.offset+h.width/2, ansi.StringWidth(one(rows[i].Root))-h.width))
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
	w := h.width
	var lines []string
	add := func(s string) { lines = append(lines, fill(s, w)) }
	add(blue.Render(h.tabs()))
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
	add(title)
	visible := h.height - 7
	start := max(0, min(i-visible/2, len(rows)-visible))
	for j := start; j < min(len(rows), start+visible); j++ {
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
			line = selectedRow.Render(fill(line, w))
		} else if t.Alert {
			line = warnStyle.Render(fill(line, w))
		}
		add(line)
	}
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
		add(ansi.Cut(one(t.Root), h.offset, h.offset+w))
		if h.notice != "" {
			add(h.notice)
		} else if t.Kind == "openfactory" {
			add("OpenFactory · " + tr("快照 ", "snapshot ") + t.Order)
		} else {
			add(tr("Enter 仅打开可信项目", "Enter only if trusted"))
		}
	}
	add(tr("↑↓ 选 ←→ 路径 r 刷新 q 退", "↑↓ Pick ←→ Path r Sync q End"))
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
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
