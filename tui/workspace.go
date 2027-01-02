package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Workspace struct {
	controlNode        *nodeControl
	HubTarget          *HubTarget
	pool               *workPanel
	checks             verificationPanel
	watch              *checkWatch
	OwnsScheduler      bool
	stopBefore         time.Time
	triage             triageState
	UpdateNotice       string
	resumeKey          string
	splitPercent       int
	draggingSplit      bool
	dev                devState
	settings           *settings
	sizeKnown          bool
	studio             studioState
	attemptedTakeovers map[string]bool
	notified           map[alertKey]int
	historyActivity    activityHistory
	timelineOpen       bool
	executionOpen      bool
	execution          executionHistory
	monitor            *monitor
	editor             *assignmentEditor
	available          map[string]bool
	ProjectRoots       []string
	TargetProject      string
	picker             projectPicker
	expanded           map[string]bool
	lastTeam           *teamRun
	dismissed          string
	lastStart          time.Time
	team               *teamRun
	teamOpen           bool
	teamScroll         int
	pausedID           string
	pausedLog          []EventLine
	animationPending   bool
	motion             motionClock
	SkippedProjects    int
	leftovers          bool
	graph              graphState
	tabs               [5]int
	query              [5]string
	searching          bool
	beforeSearch       string
	patch, patchTitle  string
	patchSeq           int

	Model
	page                    int
	rows                    []row
	pos, scroll, helpScroll int
	follow                  bool
	NextProject             bool
	showActivity            bool
	activityOffset          int
	focus, logs, zoom, help bool
	quickStart              bool
	cursors                 [5]int
	cache                   *reportCache
}

func NewWorkspace(opts Options) Workspace {
	w := Workspace{available: localProviders(), Model: NewModel(opts), cache: &reportCache{}}
	if opts.Client != nil {
		w.studio.docs = projectDocs(filepath.Dir(w.runtimeDir))
	}
	w.switchTo(0)
	return w
}
func (w *Workspace) ShowWorkflow() { w.switchTo(1) }
func (w *Workspace) choose(i int) {
	if w.pos != i {
		w.graph.dx = 0
		w.graph.dy = 0
	}
	w.pos = max(0, min(i, len(w.rows)-1))
	w.cursors[w.page] = w.pos
	w.scroll = 0
	w.detailSession = ""
	if len(w.rows) == 0 {
		return
	}
	r := w.rows[w.pos]
	if r.review >= 0 {
		w.reviewsTab.selection = r.review
	}
	if r.queue >= 0 {
		w.queueTab.table.SetCursor(r.queue)
	}
	if w.logs && w.pausedID != "" && w.pausedID != r.ID {
		w.follow = true
		w.pausedLog = nil
		w.pausedID = ""
	}
	if w.logs && r.ID != "root" {
		w.detailSession = r.ID
	}
}
func (w *Workspace) rebuild() {
	key := ""
	if w.pos < len(w.rows) {
		key = w.rows[w.pos].key
	}
	w.rows = w.items(w.page)
	pos, off := w.pos, w.scroll
	for i, r := range w.rows {
		if r.key == key {
			pos = i
			break
		}
	}
	w.choose(pos)
	if len(w.rows) > 0 && w.rows[w.pos].key == key {
		w.scroll = off
	}
}
func (w Workspace) delegate(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tickMsg); ok && w.showActivity && w.client != nil {
		return w, w.Model.refreshSnapshot(true)
	}
	if _, ok := msg.(tickMsg); ok && w.detailSession == "" && len(w.rows) > 0 && w.patch == "" {
		selected := w.rows[w.pos]
		for _, agent := range w.snapshot.Active {
			if agent.ID == selected.ID && agent.ID != "" {
				copy := w.Model
				copy.detailSession = agent.ID
				return w, copy.refresh()
			}
		}
	}
	next, cmd := w.Model.Update(msg)
	w.Model = next.(Model)
	if _, ok := msg.(snapshotMsg); ok {
		off := w.scroll
		w.rebuild()
		if w.patch != "" {
			w.scroll = off
		}
	}
	return w, cmd
}

func (w Workspace) Init() tea.Cmd { return w.refresh() }
func (w Workspace) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case motionTick:
		if w.motion.interval == 0 || m != w.motion.ticket {
			return w, nil
		}
		if w.motionInterval() != w.motion.interval {
			return w.scheduleAnimation(nil)
		}
		w.motion.effects.advance(w.motion.interval)
		if !w.motion.effects.active() && len(w.motion.paths) == 0 {
			w.motion.interval = 0
			w.motion.frame = 0
			return w, nil
		}
		w.motion.frame++
		if delay := w.motionInterval(); delay != w.motion.interval {
			w.motion.interval = delay
			w.motion.frame = 0
		}
		cmd := w.motion.next()
		return w, cmd
	case shimmerMsg:
		// The embedded Model's legacy timer must never rearm in Workspace.
		return w, nil
	}
	next, cmd := w.update(msg)
	board := next.(Workspace)
	board.observeBoard(w, msg)
	return board.scheduleAnimation(cmd)
}
func (w Workspace) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		w.sizeKnown = true
	}
	// Keep updates flowing while an invisible dialog cannot accept user input.
	if (w.sizeKnown || w.width > 0 && w.height > 0) && w.tooSmall() {
		switch v := msg.(type) {
		case tea.KeyPressMsg:
			if v.String() == "ctrl+c" {
				return w, tea.Quit
			}
			return w, nil
		case tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg:
			return w, nil
		}
	}
	if result, ok := msg.(verificationResult); ok {
		cmd := w.applyChecks(result)
		return w, cmd
	}
	if w.pool != nil {
		if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
			return w, tea.Quit
		}
		if w.workInput(msg) {
			return w, nil
		}
	}
	if w.checks.open {
		switch v := msg.(type) {
		case tea.KeyPressMsg:
			if v.String() == "ctrl+c" {
				return w, tea.Quit
			}
			cmd := w.checksKey(v.String())
			return w, cmd
		case tea.MouseClickMsg, tea.PasteMsg:
			return w, nil
		case tea.MouseWheelMsg:
			if v.Button == tea.MouseWheelDown {
				w.checksKey("down")
			} else if v.Button == tea.MouseWheelUp {
				w.checksKey("up")
			}
			return w, nil
		}
	}
	if w.settings != nil {
		switch m := msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg, tea.MouseWheelMsg, tea.PasteMsg:
			if key, ok := m.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
				return w, tea.Quit
			}
			w.settings.width, w.settings.height = w.width, w.height
			if w.settings.input(msg) {
				w.settings = nil
			}
			return w, nil
		}
	}
	if cmd, handled := w.nodeInput(msg, w.applyNode); handled {
		return w, cmd
	}
	if w.activityInput(msg) {
		return w, nil
	}
	if w.patch == "" && w.resizeInput(msg) {
		return w, nil
	}
	if !w.devBlocked() {
		switch v := msg.(type) {
		case tea.KeyPressMsg:
			if w.devKey(v.String()) {
				return w, nil
			}
		case tea.PasteMsg:
			if w.patch != "" && w.dev.editing && !w.dev.trends {
				w.pasteFilter(v.Content)
				return w, nil
			}
		case tea.MouseClickMsg, tea.MouseWheelMsg:
			if wheel, ok := msg.(tea.MouseWheelMsg); ok && w.dev.trends && w.dev.quality {
				if wheel.Button == tea.MouseWheelUp {
					w.scrollQuality(-3)
				} else if wheel.Button == tea.MouseWheelDown {
					w.scrollQuality(3)
				}
			}
			if w.dev.trends || w.patch != "" && w.dev.editing {
				return w, nil
			}
		}
	}
	if w.studio.menu != "" && w.menuInput(msg) {
		return w, nil
	}
	switch v := msg.(type) {
	case projectResult:
		cmd := w.applyProject(v)
		return w, cmd
	case projectRefresh:
		if w.picker.open && w.picker.seq == int(v) {
			cmd := w.refreshProjects()
			return w, cmd
		}
		return w, nil
	case teamAck:
		if w.team != nil && w.team.Sending == v.ID {
			w.team.Sending = ""
			if v.err != nil {
				w.team.stop(tr("未确认接收，请检查队列 · ", "Unconfirmed. Check queue · ") + one(v.err.Error()))
			}
		}
		return w, nil
	case notificationError:
		w.statusLine = tr("系统通知发送失败，请按 F8 查看", "Notification failed. Press F8 for details.")
		return w, nil
	case snapshotMsg:
		if v.err == nil {
			w.syncTeam()
		}
		next, cmd := w.delegate(msg)
		w = next.(Workspace)
		if v.err == nil {
			if verify := w.pollWatch(); verify != nil {
				cmd = tea.Batch(cmd, verify)
			}
			w.observeActivity()
			w.restoreSelection()
			w.focusTarget()
			if notify := w.notifyAlerts(); notify != nil {
				cmd = tea.Batch(cmd, notify)
			}
		}
		if v.err == nil && w.team != nil && w.client == nil {
			phase := w.team.Phase
			send := w.dispatchTeam()
			if phase != w.team.Phase {
				w.teamScroll = 0
			}
			if send != nil {
				return w, tea.Batch(cmd, send)
			}
		}
		return w, cmd
	case tea.KeyPressMsg:
		if w.monitor != nil {
			key := v.String()
			if key == "8" && w.compactTerminal() {
				key = "f8"
			}
			cmd := w.monitorKey(key)
			return w, cmd
		}
		if (v.Code == tea.KeyF8 || (v.String() == "8" && w.compactTerminal())) && !w.picker.open && !w.taskEditor.open && !w.teamOpen && !w.help && !w.searching && !w.steerOpen && w.confirm == "" && w.patch == "" {
			w.monitor = &monitor{}
			return w, nil
		}
		if w.picker.open {
			cmd := w.projectKey(v.String())
			return w, cmd
		}
		if (v.Code == tea.KeyF9 || (w.compactTerminal() && v.String() == "9")) && !w.teamOpen && !w.help && !w.searching && !w.taskEditor.open && !w.steerOpen && w.confirm == "" && w.patch == "" && !w.quitPending && !w.deletePending {
			w.showSettings()
			return w, nil
		}
		if v.Code == tea.KeyF6 && len(w.ProjectRoots) > 0 && !w.teamOpen && !w.help && !w.searching && !w.taskEditor.open && !w.steerOpen && w.confirm == "" && w.patch == "" {
			w.picker.open = true
			w.picker.pos = max(0, slices.Index(w.ProjectRoots, filepath.Dir(w.runtimeDir)))
			cmd := w.refreshProjects()
			return w, cmd
		}
		if w.teamOpen {
			if w.interventionKey(v.String()) {
				return w, nil
			}
			cmd := w.teamKey(v)
			return w, cmd
		}
		if v.Code == tea.KeyF7 && w.taskEditor.open && !w.taskEditor.edit {
			w.applyAdvice()
			return w, nil
		}
		if w.taskEditor.open && w.taskEditor.plan != "" && v.Code == tea.KeyTab {
			return w, nil
		}
		if w.taskEditor.open && w.taskEditor.plan != "" && v.Code == tea.KeyEnter {
			if strings.TrimSpace(w.taskEditor.prompt) == "" {
				return w, nil
			}
			v.Code = tea.KeyF5
		}
		if w.compactTerminal() && v.String() == "6" && !w.taskEditor.open && w.team != nil {
			v.Code = tea.KeyF5
		}
		if v.Code == tea.KeyF5 && !w.help && !w.searching && !w.steerOpen && w.confirm == "" && w.patch == "" {
			if w.team != nil && w.team.Phase >= finished && w.taskEditor.open && !w.taskEditor.edit && strings.TrimSpace(w.taskEditor.prompt) != "" {
				w.lastTeam = w.team
				w.team = nil
			}
			if w.team == nil && w.taskEditor.open && !w.taskEditor.edit && strings.TrimSpace(w.taskEditor.prompt) != "" {
				w.team = newTeam(strings.TrimSpace(w.taskEditor.prompt))
				if w.taskEditor.plan == "audit" {
					w.team.Template = 2
				}
			}
			if w.team != nil {
				w.teamOpen = true
				w.teamScroll = 0
			} else if !w.taskEditor.open {
				w.taskEditor.OpenNew()
			}
			return w, nil
		}
	case tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg:
		if w.monitor != nil {
			w.alertPointer(msg)
			return w, nil
		}
		if w.taskEditor.open && !w.teamOpen && !w.picker.open && !w.tooSmall() && w.compactTerminal() {
			if m, ok := msg.(tea.MouseClickMsg); ok {
				if code := w.taskTouchKey(m.Mouse()); code != 0 {
					return w.update(tea.KeyPressMsg{Code: code})
				}
				return w, nil
			}
		}
		if w.teamOpen && !w.picker.open {
			if paste, ok := msg.(tea.PasteMsg); ok && w.editing() && w.editor.modelInput {
				w.editAssignment("", paste.Content)
			} else {
				w.teamTouch(msg)
			}
			return w, nil
		}
		if w.picker.open {
			return w, nil
		}
	}
	if m, ok := msg.(patchMsg); ok {
		if m.seq == w.patchSeq {
			w.patch = m.body
		}
		return w, nil
	}
	if w.filterInput(msg) {
		return w, nil
	}
	if !w.taskEditor.open && !w.steerOpen && w.confirm == "" {
		if w.patch != "" {
			switch m := msg.(type) {
			case tea.MouseClickMsg:
				return w, nil
			case tea.MouseWheelMsg:
				end := w.maxOffset()
				delta := 3
				if m.Button == tea.MouseWheelUp {
					delta = -3
				}
				w.scroll = max(0, min(end, w.scroll+delta))
				return w, nil
			case tea.KeyPressMsg:
				switch m.String() {
				case "q", "esc", "left", "h", "d":
					w.closePatch()
					return w, nil
				case "+", "=", "j", "down", "k", "up", "pgup", "pgdown", "g", "G":
				default:
					return w, nil
				}
			}
		}
		if w.help {
			switch m := msg.(type) {
			case tea.MouseWheelMsg:
				if m.Button == tea.MouseWheelDown {
					w.helpScroll += 3
				} else {
					w.helpScroll -= 3
				}
				w.helpScroll = max(0, min(w.maxOffset(), w.helpScroll))
				return w, nil
			case tea.KeyPressMsg:
				switch shortcut(m.String()) {
				case "tab", "shift+tab":
					w.quickStart = !w.quickStart
					w.helpScroll = 0
					return w, nil
				case "f1", "?":
					openGuide := m.String() == "f1"
					if w.quickStart == openGuide {
						w.help = false
					} else {
						w.quickStart = openGuide
						w.helpScroll = 0
					}
					return w, nil
				case "pgup", "pgdown", "g", "G":
					_, n := w.helpContent()
					switch m.String() {
					case "pgup":
						w.helpScroll = max(0, w.helpScroll-n)
					case "pgdown":
						w.helpScroll = min(w.maxOffset(), w.helpScroll+n)
					case "g":
						w.helpScroll = 0
					case "G":
						w.helpScroll = w.maxOffset()
					}
					return w, nil
				case "j", "down":
					w.helpScroll = min(w.maxOffset(), w.helpScroll+1)
					return w, nil
				case "k", "up":
					w.helpScroll = max(0, w.helpScroll-1)
					return w, nil
				}
				w.help = false
				return w, nil
			case tea.MouseClickMsg:
				w.help = false
				return w, nil
			}
		} else {
			switch m := msg.(type) {
			case tea.MouseClickMsg:
				if m.Button == tea.MouseLeft {
					w.point(m.Mouse(), 0)
				}
				return w, nil
			case tea.MouseWheelMsg:
				if (m.Button == tea.MouseWheelLeft || m.Button == tea.MouseWheelRight) && w.graphOpen() && w.dependencyGraph() {
					l, _, _ := w.cols()
					if m.X >= l && m.Y > w.navHeight() && m.Y < w.height-1 {
						dir := 1
						if m.Button == tea.MouseWheelLeft {
							dir = -1
						}
						w.point(m.Mouse(), dir)
					}
				} else if m.Button == tea.MouseWheelUp {
					w.point(m.Mouse(), -1)
				} else if m.Button == tea.MouseWheelDown {
					w.point(m.Mouse(), 1)
				}
				return w, nil
			}
		}
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || w.taskEditor.open || w.steerOpen || w.confirm != "" {
		return w.delegate(msg)
	}
	key := k.String()
	w.UpdateNotice = ""
	w.SkippedProjects = 0
	if k.Code == tea.KeyF4 && w.patch == "" && w.draft != nil {
		w.taskEditor = *w.draft
		w.draft = nil
		w.statusLine = ""
		return w, nil
	}
	if w.patch == "" {
		key = shortcut(key)
	}
	if w.logs && (key == "up" || key == "k" || key == "pgup" || key == "g") {
		w.pauseLog()
	}
	if w.page == 3 && !w.focus && len(w.rows) > 0 && (key == "space" || key == " ") && w.rows[w.pos].group != "" {
		if w.expanded == nil {
			w.expanded = map[string]bool{}
		}
		id := w.rows[w.pos].group
		w.expanded[id] = !w.expanded[id]
		w.rebuild()
		return w, nil
	}
	if key == "w" {
		show := !w.leftovers
		w.tabs[1] = 2
		w.query[1] = ""
		w.switchTo(1)
		w.leftovers = show
		w.rows = nil
		w.pos = 0
		w.rebuild()
		return w, nil
	}
	if key == "b" && w.patch == "" && !w.devBlocked() {
		w.openWork()
		return w, nil
	}
	if key == "v" && w.patch == "" && !w.devBlocked() {
		w.openChecks()
		return w, nil
	}
	if w.patch == "" && w.studioKey(key) {
		return w, nil
	}
	if w.graphOpen() && w.graphKey(key) {
		return w, nil
	}
	if key == "[" || key == "]" {
		if key == "[" {
			w.cycle(-1)
		} else {
			w.cycle(1)
		}
		return w, nil
	}
	if key == "/" && w.page != 4 {
		w.beforeSearch = w.query[w.page]
		w.searching = true
		w.focus = false
		w.zoom = false
		w.logs = false
		w.detailSession = ""
		w.deletePending = false
		return w, nil
	}
	if key == "esc" && !w.focus && w.query[w.page] != "" {
		w.query[w.page] = ""
		w.rebuild()
		return w, nil
	}
	if key == "d" && len(w.rows) > 0 {
		w.statusLine = ""
		cmd := w.openPatch()
		return w, cmd
	}
	if key == "q" {
		if w.OwnsScheduler && (len(w.snapshot.Active) > 0 || w.team != nil && (w.team.Phase == planning || w.team.Phase == executing)) && !w.now().Before(w.stopBefore) {
			w.stopBefore = w.now().Add(4 * time.Second)
			w.statusLine = tr("任务运行中，再按 q 停止本次调度器", "Busy · q again to stop this scheduler")
			return w, nil
		}
		return w, tea.Quit
	}
	switch key {
	case "ctrl+o":
		if MultipleProjects {
			w.NextProject = true
			return w, tea.Quit
		}
	case "R", "V":
		w.handoff(key == "V")
		return w, nil
	case "f":
		if w.logs {
			if w.follow {
				w.pauseLog()
			} else {
				w.follow = true
				w.pausedLog = nil
				w.pausedID = ""
			}
		}
		return w, nil
	case "?", "f1":
		w.quickStart = key == "f1"
		w.helpScroll = 0
		w.help = true
		return w, nil
	case "+", "=":
		w.zoom = !w.zoom
		w.focus = true
		return w, nil
	case "0":
		w.focus = true
		return w, nil
	}
	if key != "backspace" {
		w.deletePending = false
	}
	switch key {
	case "esc", "left", "h":
		w.leaveReading()
	case "j", "down", "k", "up":
		delta := 1
		if key == "k" || key == "up" {
			delta = -1
		}
		if w.focus {
			end := w.maxOffset()
			w.scroll = max(0, min(end, min(w.scroll, end)+delta))
		} else {
			w.choose(w.pos + delta)
		}
	case "pgdown", "pgup", "g", "G":
		if w.focus {
			end := w.maxOffset()
			step := max(1, w.height-10)
			switch key {
			case "g":
				w.scroll = 0
			case "G":
				w.scroll = end
			case "pgdown":
				w.scroll = min(end, w.scroll+step)
			case "pgup":
				w.scroll = max(0, min(w.scroll, end)-step)
			}
		} else if key == "g" {
			w.choose(0)
		} else if key == "G" {
			w.choose(len(w.rows) - 1)
		} else if key == "pgdown" {
			w.choose(w.pos + max(1, w.height-8))
		} else {
			w.choose(w.pos - max(1, w.height-8))
		}
	case "l":
		if len(w.rows) > 0 && w.rows[w.pos].ID != "" && w.rows[w.pos].ID != "root" {
			w.pausedID = ""
			w.pausedLog = nil
			w.logs = !w.logs
			w.follow = w.logs
			w.focus = true
			w.choose(w.pos)
			if w.logs {
				w.scroll = w.maxOffset()
			}
		}
	case "enter", "right":
		if len(w.rows) == 0 {
			return w, nil
		}
		w.readSelection()
	case "m", "x", "c":
		if w.page == 2 && !w.focus && len(w.rows) > 0 && w.rows[w.pos].review >= 0 {
			w.detailSession = ""
			w.logs = false
			return w.delegate(msg)
		}
	case "e", "backspace":
		if w.page == 1 && !w.focus && len(w.rows) > 0 && w.rows[w.pos].queue >= 0 {
			w.detailSession = ""
			w.logs = false
			return w.delegate(msg)
		}
	case "p", "`", "ctrl+c":
		w.logs = false
		w.detailSession = ""
		return w.delegate(msg)
	}
	return w, nil
}

var muted = lipgloss.NewStyle().Foreground(lipgloss.Color("#9297aa"))
var blue = lipgloss.NewStyle().Foreground(theme.Info)
var selectedRow = selectedRowStyle

func fill(s string, n int) string {
	if n <= 0 {
		return ""
	}
	s = ansi.Truncate(s, n, "…")
	return s + strings.Repeat(" ", max(0, n-lipgloss.Width(s)))
}
func stateBadge(s string) string {
	switch s {
	case "doc":
		return muted.Render(tr("只读", "Read"))
	case "group":
		return muted.Render(tr("组", "Group"))
	case "waiting":
		return muted.Render(tr("◷ 等待", "◷ Waiting"))
	case "tree":
		return blue.Render("⑂ Git")
	case "merged":
		return successStyle.Render(tr("✓ 合并", "✓ Merged"))
	case "rejected":
		return errorStyle.Render(tr("× 拒绝", "× Rejected"))
	case "completed", "done":
		return successStyle.Render(tr("✓ 完成", "✓ Done"))
	case "failed", "error":
		return errorStyle.Render(tr("× 失败", "× Failed"))
	case "review", "pending_review":
		return warnStyle.Render(tr("◆ 待审", "◆ Review"))
	case "running", "active", "merging", "spawning":
		return blue.Render(tr("● 运行", "● Active"))
	case "cancelled", "killed":
		return muted.Render(tr("× 取消", "× Canceled"))
	case "idle":
		return muted.Render(tr("○ 空闲", "○ Idle"))
	case "paused":
		return warnStyle.Render(tr("Ⅱ 暂停", "Ⅱ Paused"))
	case "pending", "queued", "ready":
		return muted.Render(tr("○ 排队", "○ Queued"))
	case "exited":
		return muted.Render(tr("· 退出", "· Exited"))
	default:
		return muted.Render("· " + nonEmpty(s, tr("未知", "Unknown")))
	}
}
func (w *Workspace) pauseLog() {
	if !w.logs || !w.follow || len(w.rows) == 0 {
		return
	}
	w.scroll = w.maxOffset()
	w.pausedID = w.rows[w.pos].ID
	w.pausedLog = append([]EventLine(nil), w.snapshot.EventsBySession[w.pausedID]...)
	w.follow = false
}
func (w Workspace) text(width int) []string {
	if w.patch != "" {
		if w.cache == nil || w.cache.body != "\x00"+w.patch || w.cache.width != width {
			c := reportCache{"\x00" + w.patch, width, renderPatch(w.patch, width)}
			if w.cache == nil {
				w.cache = &c
			} else {
				*w.cache = c
			}
		}
		return w.cache.lines
	}

	if len(w.rows) == 0 {
		return []string{w.empty(w.page)}
	}
	r := w.rows[w.pos]
	var lines []string
	add := func(s string) { lines = append(lines, strings.Split(ansi.Hardwrap(s, max(8, width), false), "\n")...) }
	add(titleStyle.Render(one(r.Title)))
	status := stateBadge(r.State)
	if r.State == "completed" || r.State == "done" {
		status = successStyle.Render(tr("✓ 执行结束", "✓ Finished"))
	}
	meta := []string{status}
	if r.Agent != "" {
		model := one(r.Model)
		if model == "default" || model == "" {
			model = tr("默认模型", "Default")
		}
		meta = append(meta, one(r.Agent)+" / "+model)
	}
	if !r.Started.IsZero() {
		meta = append(meta, r.Started.Local().Format("01-02 15:04"))
	}
	if r.Seconds > 0 {
		meta = append(meta, durationLabel(r.Seconds))
	}
	add(strings.Join(meta, "  "))
	if !w.logs && r.Order != "" && r.group == "" {
		add(blue.Render(orderLifecycle(r.record, r.review >= 0, w.snapshot.evidence[r.Order].State)))
	}
	if w.page == 3 && !w.logs {
		for _, line := range w.runStats(r, width) {
			add(line)
		}
	}
	if w.page == 4 && !w.logs && r.ID == "root" {
		lines = append(lines, usageLines(w.snapshot, width)...)
		add("")
		add(titleStyle.Render(tr("执行者健康 · 各取最近 20 次", "Agent health · last 20 each")))
		add(muted.Render(tr("F8 → h 查看历史问题", "F8 → h for past issues")))
		for _, line := range healthLines(w.snapshot.History) {
			add(line)
		}
		add("")
	}
	if w.logs {
		add(blue.Render(tr("会话日志", "Session log")))
	} else if r.review >= 0 {
		add(warnStyle.Render(tr("等待审批   d 差异   v 验收", "Awaiting review · d Diff · v Checks")))
		if r.review < len(w.snapshot.PendingReviews) {
			for _, line := range w.snapshot.verificationLines(w.snapshot.PendingReviews[r.review].OrderID) {
				add(line)
			}
		}
	}
	add("")
	if w.logs {
		events := w.snapshot.EventsBySession[r.ID]
		if !w.follow && w.pausedID == r.ID {
			events = w.pausedLog
		}
		if len(events) == 0 {
			add(muted.Render(tr("正在读取日志，暂无事件", "Loading log · No events yet")))
		}
		for _, ev := range events {
			add(muted.Render(ev.At.Local().Format("15:04:05")) + " " + blue.Render(one(ev.Label)) + " " + plain(ev.Body))
		}
		return lines
	}
	if r.audit.Base != "" {
		if r.audit.Owner == "" {
			add(warnStyle.Render(tr("遗留候选 · 当前无运行或待审核工单关联", "Potential leftover · No active order or review")))
		}
		add(r.badge() + "  " + r.audit.detail())
		add("")
	} else if r.Decision == "merged" {
		add(successStyle.Render(tr("调度器已记录合并 · 当前无工作树可复核", "Merge recorded · No worktree available for verification")))
	} else if r.Decision == "rejected" {
		add(errorStyle.Render(tr("审核结果 · 已拒绝", "Review · Rejected")))
	} else if r.ID != "" && r.ID != "root" && (r.State == "done" || r.State == "completed") {
		add(muted.Render(tr("执行结束 · 未找到可核验的 Git 交付记录", "Finished · No verifiable Git delivery record")))
	}
	if r.path != "" && r.State != "tree" {
		add(blue.Render(tr("工作树 · ", "Worktree · ") + one(filepath.Base(r.path)) + tr("   d 差异", "   d Diff")))
	}
	for _, v := range w.snapshot.Active {
		if v.ID == r.ID {
			info := []string{one(v.TaskKey), one(v.Health)}
			if v.ContextWindowUsagePct > 0 {
				info = append(info, fmt.Sprintf(tr("上下文估算 %.0f%%", "Est. context %.0f%%"), 100*v.ContextWindowUsagePct))
			}
			if v.RetryCount > 0 {
				info = append(info, fmt.Sprintf(tr("重试 %d", "Retries %d"), v.RetryCount))
			}
			add(strings.Join(info, "  "))
			if v.DispatchWarning != "" {
				add(warnStyle.Render(one(v.DispatchWarning)))
			}
			events := w.snapshot.EventsBySession[v.ID]
			if len(events) > 0 {
				add(blue.Render(tr("最近活动", "Recent activity")))
				for _, ev := range events[max(0, len(events)-5):] {
					add(muted.Render(ev.At.Local().Format("15:04:05")) + " " + one(ev.Label) + " " + ansi.Truncate(one(ev.Body), width*2, "…"))
				}
			}
		}
	}
	if r.Action != "" {
		add(blue.Render(tr("当前操作", "Current action")))
		add(r.Action)
		add("")
	}
	if r.Body != "" {
		if r.promptOnly {
			add(muted.Render(tr("任务描述", "Task description")))
		}
		if w.cache == nil || w.cache.body != r.Body || w.cache.width != width {
			c := reportCache{r.Body, width, reportLines(r.Body, width)}
			if w.cache == nil {
				w.cache = &c
			} else {
				*w.cache = c
			}
		}
		lines = append(lines, w.cache.lines...)
	} else if r.Action == "" {
		if r.ID != "" {
			add(muted.Render(tr("暂无报告，按 l 查看会话日志", "No report yet · l Session log")))
		} else {
			add(muted.Render(tr("暂无报告", "No report yet")))
		}
	}
	return lines
}
func (w Workspace) maxOffset() int {
	if w.help {
		lines, n := w.helpContent()
		return len(lines) - n
	}
	_, right, h := w.cols()
	return max(0, len(w.text(right))-h)
}
func (w Workspace) View() tea.View {

	v := tea.NewView(w.screen())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// Share the same read-only action between Enter, Right and the phone bar.
func (w *Workspace) readSelection() {
	if w.portrait() {
		w.choose(w.phoneTarget())
	}
	w.focus = true
	w.scroll = 0
}
func (w *Workspace) leaveReading() {
	w.zoom = false
	w.focus = false
	w.logs = false
	w.detailSession = ""
	w.scroll = 0
}
