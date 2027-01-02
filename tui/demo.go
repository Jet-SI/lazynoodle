package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

// Demo owns only a synthetic snapshot. It never starts Workspace.Init, loads
// project documents, or forwards input to the live control handlers.
type Demo struct {
	board       Workspace
	interactive bool
}

// Interactive enables presentation ticks without attaching a scheduler.
func (d Demo) Interactive() Demo { d.interactive = true; return d }

func NewDemo() Demo {
	w := Workspace{Model: NewModel(Options{RuntimeDir: "relay/.noodle"}), cache: &reportCache{}}
	w.width, w.height = 90, 24
	s := &w.snapshot
	s.Branch = "main"
	s.LoopState = "running"
	s.Mode = "supervised"
	for _, a := range []Session{
		{ID: "stream", Provider: "codex", Title: tr("断线重连", "Reconnect after disconnect"), DurationSeconds: 240, IdleSeconds: 155, CurrentAction: tr("检查重连后的未读消息", "Checking unread messages after reconnecting")},
		{ID: "api", Provider: "claude", Title: tr("实现接口", "Implement API"), DurationSeconds: 133, CurrentAction: tr("添加分页支持", "Adding pagination")},
		{ID: "tests", Provider: "agy", Title: tr("回归测试", "Regression tests"), DurationSeconds: 102, CurrentAction: tr("验证搜索筛选", "Testing search filters")},
	} {
		a.Status, a.TaskKey = "running", "execute"
		s.Active = append(s.Active, a)
		s.ActiveOrderIDs = append(s.ActiveOrderIDs, a.ID)
		s.Orders = append(s.Orders, snapshot.Order{ID: a.ID, Title: a.Title, Status: "active", Stages: []snapshot.Stage{{SessionID: a.ID, Provider: a.Provider, TaskKey: a.TaskKey, Status: "active"}}})
	}
	review := record{ID: "readme", Order: "docs", Title: tr("完善安装说明", "Improve installation guide"), Agent: "claude", State: "done", Seconds: 42, Body: tr("已补充校验下载文件的步骤。按 d 检查示例差异。", "Added a download verification step. Press d for the sample diff.")}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: review.Order, Title: review.Title, Provider: review.Agent, SessionID: review.ID}}
	s.History.Records = []record{review, {ID: "search", Order: "search", Title: tr("搜索筛选", "Search filters"), Agent: "agy", Seconds: 65, State: "done", Decision: "merged", Body: tr("搜索结果已按状态筛选，12 项测试通过。", "Filtered results by status. All 12 tests passed.")}}
	s.History.Index = map[string]record{review.ID: review}
	w.ShowWorkflow()
	return Demo{board: w}
}

// NewTeamDemo exercises the real dependency view without starting a scheduler.
func NewTeamDemo() Demo {
	d := NewDemo()
	w := &d.board
	s := &w.snapshot
	t := &teamRun{Phase: executing, Goal: tr("发布搜索功能", "Ship search"), Plan: job{ID: "demo-plan", Agent: "codex", Sent: true, Done: true}}
	for i, a := range s.Active {
		s.Active[i].WorktreeName = a.ID
		t.Steps = append(t.Steps, teamStep{proposal: proposal{Prompt: a.Title}, Work: job{ID: a.ID, Agent: a.Provider, Sent: true, Prompt: a.Title}})
	}
	t.Steps = append(t.Steps, teamStep{proposal: proposal{Prompt: tr("集成验证", "Integration checks"), After: []int{1, 2, 3}}, Work: job{ID: "verify", Agent: "codex"}})
	s.EventsBySession = map[string][]EventLine{
		"stream": {{Label: "Read", Body: "stream.go"}},
		"api":    {{Label: "Edit", Body: "api/search.go"}},
		"tests":  {{Label: "Bash", Body: "go test ./search"}, {Label: "test_progress", Body: tr("已运行 8/12", "8/12 run")}},
	}
	s.Trees = []gitTree{{Name: "api", audit: delivery{Tracked: 1, Paths: [3]string{"api/search.go"}}}}
	now := w.alertTime()
	for _, item := range []struct {
		id   string
		ages []int
	}{{"stream", []int{155}}, {"api", []int{19}}, {"tests", []int{47, 8}}} {
		for i, age := range item.ages {
			s.EventsBySession[item.id][i].At = now.Add(-time.Duration(age) * time.Second)
		}
	}
	w.team = t
	w.observeActivity()
	w.ShowWorkflow()
	w.choose(1)
	return d
}

func (Demo) Init() tea.Cmd { return nil }

func (d Demo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Keep demo input isolated from the live scheduler. Only presentation
	// ticks use Workspace.Update; keys stay in the read-only demo handler.
	if tick, ok := msg.(motionTick); d.interactive && ok {
		board, cmd := d.board.Update(tick)
		d.board = board.(Workspace)
		return d, cmd
	}
	before := d.board
	cmd := d.handleInput(msg)
	if !d.interactive || cmd != nil {
		return d, cmd
	}
	d.board.observeBoard(before, msg)
	board, cmd := d.board.scheduleAnimation(nil)
	d.board = board.(Workspace)
	return d, cmd
}

// Demo controls have no client, store, or command dispatch path.
func (d *Demo) openNode() {
	w := &d.board
	r := w.rows[w.pos]
	c := &nodeControl{simulation: true, team: w.team, id: r.ID, agent: r.Agent, title: dependencyLabel(r), order: r.Order, canSteer: exactLive(w.snapshot, r.ID, r.Agent)}
	if w.team.Paused && r.Order == "verify" {
		for _, p := range []string{"codex", "agy"} {
			if p != r.Agent {
				c.choices = append(c.choices, p)
			}
		}
	}
	w.controlNode = c
}

func (d *Demo) simulateNode(c *nodeControl) tea.Cmd {
	w := &d.board
	t := *w.team
	t.Steps = slices.Clone(t.Steps)
	switch c.mode {
	case "pause":
		t.Paused = !t.Paused
	case "reassign":
		for i, x := range t.Steps {
			if t.Paused && x.Work.ID == c.order && !x.Work.Sent {
				t.Steps[i].setWorker(c.choices[c.choice])
			}
		}
	case "steer":
		s := &w.snapshot
		s.Active = slices.Clone(s.Active)
		for i, a := range s.Active {
			if a.ID == c.id {
				s.Active[i].IdleSeconds = 0
				s.Active[i].CurrentAction = tr("模拟收到指令", "Simulated instruction received")
			}
		}
		w.observeActivity()
	}
	w.team = &t
	w.observeExecution(w.alertTime())
	w.rebuild()
	return nil
}

func (d *Demo) handleInput(msg tea.Msg) tea.Cmd {
	w := &d.board
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "ctrl+c" {
		return tea.Quit
	}
	if cmd, handled := w.nodeInput(msg, d.simulateNode); handled {
		return cmd
	}
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "q" {
		return tea.Quit
	}
	if w.activityInput(msg) {
		return nil
	}
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		w.width, w.height = m.Width, m.Height
	case tea.KeyPressMsg:
		key := m.String()
		if key == "q" || key == "ctrl+c" {
			return tea.Quit
		}
		if w.tooSmall() {
			return nil
		}
		if key == "f8" || (key == "8" && w.compactTerminal()) {
			if w.monitor != nil {
				w.monitor = nil
			} else if w.patch == "" {
				w.monitor = &monitor{}
			}
			return nil
		}
		if w.monitor != nil {
			if key == "esc" || key == "left" {
				w.monitor = nil
			}
			return nil
		}
		switch key {
		case "i":
			if w.graphOpen() && w.team != nil && w.dependencyGraph() {
				d.openNode()
			}
		case "r":
			if w.graphOpen() && w.team != nil {
				s := &w.snapshot
				s.Active = slices.Clone(s.Active)
				a := &s.Active[0]
				if a.IdleSeconds >= 120 {
					a.IdleSeconds = 0
					a.CurrentAction = tr("已重连，正在同步消息", "Reconnected, syncing messages")
				} else {
					a.IdleSeconds = 155
					a.CurrentAction = tr("检查重连后的未读消息", "Checking unread messages after reconnecting")
				}
				w.observeActivity()
				w.rebuild()
			}
		case "esc", "left":
			if w.patch != "" {
				w.closePatch()
			} else {
				w.leaveReading()
			}
		case "d":
			if w.patch != "" {
				w.closePatch()
			} else if w.page == 2 && len(w.rows) > 0 && w.rows[w.pos].review >= 0 {
				w.patchTitle = "README.md"
				w.patch = "--- a/README.md\n+++ b/README.md\n@@ -1 +1,2 @@\n Download the archive.\n+Verify the SHA-256 checksum before installation."
				w.focus = true
				w.scroll = 0
			}
		case "1", "2", "3", "4", "5", "tab", "shift+tab":
			if w.patch != "" {
				w.closePatch()
			}
			w.studioKey(key)
		case "enter", "right":
			if !w.focus && len(w.rows) > 0 {
				w.readSelection()
			}
		case "a", "pgup", "pgdown", "z", "+", "space", " ":
			if w.graphOpen() {
				w.graphKey(key)
			}
		case "j", "k", "up", "down", "shift+left", "shift+right":
			if w.graphOpen() && w.graphKey(key) {
				break
			}
			if key == "shift+left" || key == "shift+right" {
				break
			}
			delta := 1
			if key == "k" || key == "up" {
				delta = -1
			}
			if w.focus {
				w.scroll = max(0, min(w.scroll+delta, w.maxOffset()))
			} else {
				w.choose(w.pos + delta)
			}
		}
	}
	return nil
}

func (d Demo) View() tea.View {
	w := d.board
	lines := strings.Split(w.screen(), "\n")
	if !w.tooSmall() && w.controlNode == nil {
		hint := tr("演示 · 只读", "Demo · read only")
		if w.width < 54 {
			hint = tr("演示", "Demo")
		}
		action := tr("5 审核", "5 Review")
		if w.graphOpen() {
			action = tr("a 活动", "a Activity") + "  " + action
		}
		if w.team != nil && w.graphOpen() {
			action = tr("i 操作  ", "i Actions  ") + action
			if w.team.Paused {
				action = tr("已暂停  ", "Paused  ") + action
			}
		}
		if w.team != nil && w.graphOpen() && w.width >= 54 {
			if w.snapshot.Active[0].IdleSeconds >= 120 {
				action += tr("  r 恢复", "  r Recover")
			} else {
				action += tr("  r 静默", "  r Idle")
			}
		}
		if w.page == 2 {
			action = tr("d 差异", "d Diff")
		}
		if w.focus {
			action = tr("Esc 返回", "Esc Back")
		}
		if w.showActivity {
			action = w.activityHelp()
		} else if w.monitor != nil {
			action = tr("Esc 返回", "Esc Back")
		} else if w.patch == "" {
			key := "F8"
			if w.compactTerminal() {
				key = "8"
			}
			action = key + tr(" 告警", " Alerts") + "  " + action
		}
		help := hint + "  " + action + tr("  q 退出", "  q Quit")
		if ansi.StringWidth(help) > w.width {
			help = hint + "  " + action + "  q"
		}
		more := tr("  1–5 切页  ↑↓ 选择  → 阅读", "  1–5 Pages  ↑↓ Select  → Read")
		if !w.showActivity && w.monitor == nil && w.patch == "" && !w.focus && ansi.StringWidth(help+more) <= w.width {
			help += more
		}
		lines[len(lines)-1] = warnStyle.Render(fill(help, w.width))
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	if w.showActivity {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}
