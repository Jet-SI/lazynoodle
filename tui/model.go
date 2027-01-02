package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

const defaultRefreshInterval = 2 * time.Second

// Type aliases re-export snapshot types so existing tui code compiles unchanged.
type (
	Session = snapshot.Session

	EventLine   = snapshot.EventLine
	FeedEvent   = snapshot.FeedEvent
	TraceFilter = snapshot.TraceFilter
)

// Re-export TraceFilter constants for use within tui/.
const (
	traceFilterAll    = snapshot.TraceFilterAll
	traceFilterTools  = snapshot.TraceFilterTools
	traceFilterThink  = snapshot.TraceFilterThink
	traceFilterTicket = snapshot.TraceFilterTicket
)

type Options struct {
	Client          *Client
	RuntimeDir      string
	RefreshInterval time.Duration
	Now             func() time.Time
}

type Model struct {
	reviewTree      gitTree
	reviewContract  bool
	draft           *TaskEditor
	attempts        attempts
	client          *Client
	confirm         string
	review          loop.PendingReviewItem
	feedback        string
	runtimeDir      string
	refreshInterval time.Duration
	now             func() time.Time

	width  int
	height int

	activeTab        Tab
	steerOpen        bool
	detailSession    string // session ID shown in actor detail view
	detailScroll     int    // line offset for actor detail scroll
	detailAutoScroll bool   // true when auto-scrolling to newest events
	detailTotalLines int    // total rendered lines (set during render)

	snapshot   Snapshot
	feedTab    FeedTab
	queueTab   QueueTab
	reviewsTab ReviewsTab
	err        error

	steerInput        string
	steerMentionOpen  bool
	steerMentionItems []string
	steerMentionIndex int
	steerMentionStart int
	statusLine        string
	statusPending     bool
	steerFailed       bool

	taskEditor      TaskEditor
	quitPending     bool
	quitDeadline    time.Time
	deletePending   bool
	deletePendingID string
	deleteDeadline  time.Time
	shimmerIndex    int
}

type tickMsg time.Time
type quitResetMsg struct{}
type deleteResetMsg struct{}
type shimmerMsg struct{}

type snapshotMsg struct {
	snapshot Snapshot
	err      error
}

type controlResultMsg struct {
	command loop.ControlCommand
	action  string
	err     error
}

type diffExitMsg struct {
	err error
}

func NewModel(opts Options) Model {
	runtimeDir := strings.TrimSpace(opts.RuntimeDir)
	if runtimeDir == "" {
		runtimeDir = ".noodle"
	}
	interval := opts.RefreshInterval
	if interval <= 0 {
		interval = defaultRefreshInterval
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return Model{
		runtimeDir: runtimeDir, client: opts.Client,
		refreshInterval: interval,
		now:             now,
		activeTab:       TabFeed,
		queueTab:        NewQueueTab(),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.refresh(),
		shimmerCmd(),
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.detailSession != "" {
			m.detailTotalLines = m.countDetailLines()
		}
		return m, nil
	case tickMsg:
		return m, m.refresh()
	case snapshotMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, tickCmd(m.refreshInterval)
		}
		m.err = nil
		m.snapshot = msg.snapshot
		if m.statusPending {
			m.statusPending = false
			m.statusLine = ""
		}
		m.feedTab.SetSnapshot(m.snapshot)
		m.queueTab.SetQueue(m.snapshot.Queue, m.snapshot.ActiveOrderIDs, m.snapshot.ActionNeeded, m.snapshot.LoopState)
		m.reviewsTab.SetPendingReviews(m.snapshot.PendingReviews)
		if m.detailSession != "" {
			m.detailTotalLines = m.countDetailLines()
		}
		if len(m.attempts) > 0 {
			if c, ok := m.attempts.next(m.snapshot, m.now()); ok {
				return m, tea.Batch(tickCmd(m.refreshInterval), sendControlCmd(m.runtimeDir, m.now, m.client, c))
			}
		}
		return m, tickCmd(m.refreshInterval)
	case controlResultMsg:
		if msg.err == nil {
			m.track(msg.command)
		}
		m.statusPending = msg.err == nil
		m.steerFailed = msg.action == "steer" && msg.err != nil
		if msg.err != nil {
			if msg.command.Action == "enqueue" && msg.command.Prompt != "" && m.draft == nil {
				c := msg.command
				var e TaskEditor
				e.OpenNew()
				e.prompt, e.skill = c.Prompt, c.Skill
				e.taskType = indexOfOrZero(taskTypes, c.TaskKey)
				e.provider = indexOfOrZero(providers, c.Provider)
				e.model = indexOfOrZero(models, c.Model)
				e.manual = true
				m.draft = &e
				m.statusLine = tr("提交未确认，请先核对队列 · F4 恢复草稿 · ", "Unconfirmed. Check queue before F4 · ") + msg.err.Error()
				return m, nil
			}
			m.statusLine = fmt.Sprintf(tr("%s 失败：%v", "%s failed: %v"), msg.action, msg.err)
			return m, nil
		}
		m.statusLine = fmt.Sprintf(tr("%s 已提交，等待调度器处理", "%s submitted, awaiting scheduler"), msg.action)
		return m, nil
	case diffExitMsg:
		if msg.err != nil {
			m.statusPending, m.steerFailed = false, false
			m.statusLine = tr("diff 执行失败：", "Diff failed: ") + msg.err.Error()
		}
		return m, nil
	case shimmerMsg:
		if len(m.snapshot.Active) > 0 {
			m.shimmerIndex = (m.shimmerIndex + 1) % 14 // len("noodle cooking")
		}
		return m, shimmerCmd()
	case quitResetMsg:
		m.quitPending = false
		return m, nil
	case deleteResetMsg:
		m.deletePending = false
		m.deletePendingID = ""
		return m, nil
	case tea.PasteMsg:
		text := strings.ReplaceAll(msg.Content, "\r", "")
		if m.confirm == "request-changes" {
			m.feedback += text
		} else if m.taskEditor.open && m.taskEditor.field == fieldPrompt {
			m.taskEditor.prompt += text
			m.taskEditor.route()
		} else if m.steerOpen {
			m.steerInput += text
		}
		return m, nil
	case tea.KeyPressMsg:
		if !m.taskEditor.open && !m.steerOpen && m.confirm == "" && msg.Code == tea.KeyTab {
			m.activeTab = (m.activeTab + 1) % 3
			m.detailSession = ""
			return m, nil
		}
		return m.handleKey(msg)
	default:
		return m, nil
	}
}

func (m Model) View() tea.View {
	view := tea.NewView(m.renderLayout())
	view.AltScreen = true
	return view
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.confirm != "" {
		return m.confirmReview(msg)
	}
	if !m.taskEditor.open && !m.steerOpen && msg.String() == "q" {
		return m, tea.Quit
	}
	if isCtrlC(msg) {
		if m.quitPending && m.now().Before(m.quitDeadline) {
			return m, tea.Quit
		}
		m.quitPending = true
		m.quitDeadline = m.now().Add(2 * time.Second)
		return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg {
			return quitResetMsg{}
		})
	}

	if msg.Code == tea.KeyEsc {
		if m.taskEditor.open {
			if !m.taskEditor.edit && strings.TrimSpace(m.taskEditor.prompt) != "" {
				copy := m.taskEditor
				m.draft = &copy
			}
			m.taskEditor.Close()
			return m, nil
		}
		if m.steerOpen {
			if m.steerMentionOpen {
				m.closeSteerMentions()
				return m, nil
			}
			m.closeSteer()
			return m, nil
		}
		if m.detailSession != "" {
			m.detailSession = ""
			return m, nil
		}
	}

	if m.steerOpen {
		return m.handleSteerKey(msg)
	}
	if m.taskEditor.open {
		return m.handleTaskEditorKey(msg)
	}
	if m.detailSession != "" {
		key := strings.ToLower(msg.String())
		switch key {
		case "1", "2", "3":
			m.detailSession = ""
			// Fall through to tab switching below.
		case "j", "down":
			m.detailScroll++
			if m.detailTotalLines > 0 {
				maxScroll := m.detailTotalLines - m.detailVisibleHeight()
				if maxScroll < 0 {
					maxScroll = 0
				}
				if m.detailScroll >= maxScroll {
					m.detailScroll = maxScroll
					m.detailAutoScroll = true
				}
			}
			return m, nil
		case "k", "up":
			m.detailScroll--
			if m.detailScroll < 0 {
				m.detailScroll = 0
			}
			m.detailAutoScroll = false
			return m, nil
		case "h", "left":
			m.navigateActor(-1)
			return m, nil
		case "l", "right":
			m.navigateActor(1)
			return m, nil
		default:
			return m, nil
		}
	}

	if msg.Code == tea.KeyBackspace || isCtrlH(msg) {
		if m.activeTab == TabQueue {
			if item, ok := m.queueTab.SelectedItem(); ok {
				if m.deletePending && m.deletePendingID == item.ID && m.now().Before(m.deleteDeadline) {
					m.deletePending = false
					m.deletePendingID = ""
					return m, sendControlCmd(m.runtimeDir, m.now, m.client, loop.ControlCommand{
						Action:  "skip",
						OrderID: item.ID,
					})
				}
				m.deletePending = true
				m.deletePendingID = item.ID
				m.deleteDeadline = m.now().Add(2 * time.Second)
				return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg {
					return deleteResetMsg{}
				})
			}
		}
		return m, nil
	}

	// Any non-backspace key cancels a pending delete confirmation.
	if m.deletePending {
		m.deletePending = false
		m.deletePendingID = ""
	}

	key := strings.ToLower(msg.String())
	switch key {
	case "1":
		m.activeTab = TabFeed
	case "2":
		m.activeTab = TabQueue
	case "3":
		m.activeTab = TabReviews
	case "?":
		// reserved
	case "`":
		return m, m.openSteer()
	case "n":
		m.taskEditor.OpenNew()
		return m, nil
	case "e":
		if m.activeTab == TabQueue {
			if item, ok := m.queueTab.SelectedItem(); ok {
				m.taskEditor.OpenEdit(item)
			}
		}
		return m, nil
	case "j", "down":
		switch m.activeTab {
		case TabFeed:
			m.feedTab.SelectDown()
		case TabQueue:
			m.queueTab.table.MoveDown(1)
		case TabReviews:
			m.reviewsTab.SelectDown()
		}
	case "k", "up":
		switch m.activeTab {
		case TabFeed:
			m.feedTab.SelectUp()
		case TabQueue:
			m.queueTab.table.MoveUp(1)
		case TabReviews:
			m.reviewsTab.SelectUp()
		}
	case "enter", "d":
		switch m.activeTab {
		case TabFeed:
			if sid := m.feedTab.SelectedSessionID(); sid != "" {
				m.openDetail(sid)
			}
		case TabQueue:
			if queueID := m.queueTab.SelectedSessionID(); queueID != "" {
				if sid := m.findSessionForQueueItem(queueID); sid != "" {
					m.openDetail(sid)
				}
			}
		case TabReviews:
			if item, ok := m.reviewsTab.SelectedItem(); ok {
				worktreePath := strings.TrimSpace(item.WorktreePath)
				if worktreePath == "" {
					m.statusPending, m.steerFailed = false, false
					m.statusLine = tr("所选审核任务没有工作树路径", "No worktree path for the selected review")
					return m, nil
				}
				baseBranch, err := exec.Command("git", "rev-parse", "--verify", "HEAD").Output()
				if err != nil {
					m.statusPending, m.steerFailed = false, false
					m.statusLine = tr("无法确定集成分支", "Cannot resolve the integration branch")
					return m, nil
				}
				cmd := exec.Command("git", "-C", worktreePath, "diff", "--no-ext-diff", "--no-textconv", "--stat", "-p", strings.TrimSpace(string(baseBranch))+"...HEAD", "--")
				cmd.Env = append(os.Environ(), "GIT_PAGER=less", "LESS=-R", "LESSSECURE=1")
				return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
					return diffExitMsg{err: err}
				})
			}
		}
	case "m", "x", "c":
		if m.activeTab == TabReviews {
			if item, ok := m.reviewsTab.SelectedItem(); ok {
				m.confirm = map[string]string{"m": "merge", "x": "reject", "c": "request-changes"}[key]
				m.review = item
				m.reviewTree = gitTree{}
				_, m.reviewContract = m.snapshot.evidence[item.OrderID]
				for _, tree := range m.snapshot.Trees {
					if tree.Name == item.WorktreeName {
						m.reviewTree = tree
						break
					}
				}
				m.feedback = ""
			}
		}
	case "left", "h":
		if m.activeTab == TabReviews {
			return m, nil
		}
		if m.activeTab != TabFeed {
			m.navigateActor(-1)
		}
	case "right", "l":
		if m.activeTab == TabReviews {
			return m, nil
		}
		if m.activeTab != TabFeed {
			m.navigateActor(1)
		}
	case "p":
		action := "pause"
		if strings.EqualFold(m.snapshot.LoopState, "paused") {
			action = "resume"
		}
		return m, sendControlCmd(m.runtimeDir, m.now, m.client, loop.ControlCommand{Action: action})
	}

	return m, nil
}

func (m Model) handleSteerKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Code == tea.KeyEnter:
		if m.steerMentionOpen && len(m.steerMentionItems) > 0 {
			selection := m.steerMentionItems[m.steerMentionIndex]
			m.applySteerMention(selection)
			return m, nil
		}
		sendCmd, ok := m.submitSteer()
		if !ok {
			return m, nil
		}
		return m, sendCmd
	case msg.Code == tea.KeyUp:
		if m.steerMentionOpen && len(m.steerMentionItems) > 0 && m.steerMentionIndex > 0 {
			m.steerMentionIndex--
		}
		return m, nil
	case msg.Code == tea.KeyDown:
		if m.steerMentionOpen && m.steerMentionIndex < len(m.steerMentionItems)-1 {
			m.steerMentionIndex++
		}
		return m, nil
	case msg.Code == tea.KeyBackspace || isCtrlH(msg):
		m.steerInput = dropLastRune(m.steerInput)
		m.refreshSteerMentions()
		return m, nil
	case msg.Code == tea.KeySpace:
		m.steerInput += " "
		m.refreshSteerMentions()
		return m, nil
	case msg.Text != "":
		m.steerInput += msg.Text
		m.refreshSteerMentions()
		return m, nil
	default:
		return m, nil
	}
}

func (m Model) handleTaskEditorKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.Code == tea.KeyEnter {
		cmd := m.taskEditor.Submit(m.runtimeDir, m.now, m.client)
		if cmd != nil {
			return m, cmd
		}
		return m, nil
	}
	cmd, handled := m.taskEditor.HandleKey(msg)
	if handled {
		return m, cmd
	}
	return m, nil
}

func isCtrlC(msg tea.KeyPressMsg) bool {
	key := msg.Key()
	return key.Code == 'c' && (key.Mod&tea.ModCtrl) != 0
}

func isCtrlH(msg tea.KeyPressMsg) bool {
	key := msg.Key()
	return key.Code == 'h' && (key.Mod&tea.ModCtrl) != 0
}

// paneWidth returns the content pane width, accounting for whether the rail
// is visible on the current tab.
func (m Model) paneWidth() int {
	if m.activeTab == TabFeed {
		w := m.width
		if w < 20 {
			w = 20
		}
		return w
	}
	compact := m.width < 80
	effectiveRailWidth := railWidth
	if compact {
		effectiveRailWidth = 8
	}
	w := m.width - effectiveRailWidth - 1
	if w < 20 {
		w = 20
	}
	return w
}

func (m *Model) openSteer() tea.Cmd {
	m.steerFailed = false
	m.steerOpen = true
	m.steerInput = ""
	m.steerMentionOpen = false
	m.steerMentionItems = nil
	m.steerMentionIndex = 0
	m.steerMentionStart = -1
	return nil
}

func (m *Model) closeSteer() {
	m.steerOpen = false
	m.steerInput = ""
	m.closeSteerMentions()
}

func (m *Model) submitSteer() (tea.Cmd, bool) {
	targets, prompt, err := parseSteerInput(m.steerInput, m.steerTargets())
	if err != nil {
		m.statusPending, m.steerFailed = false, true
		m.statusLine = tr("引导失败：", "Steer failed: ") + err.Error()
		return nil, false
	}
	m.closeSteer()
	cmds := make([]tea.Cmd, 0, len(targets))
	for _, target := range targets {
		cmds = append(cmds, sendControlCmd(m.runtimeDir, m.now, m.client, loop.ControlCommand{
			Action: "steer",
			Target: target,
			Prompt: prompt,
		}))
	}
	if len(cmds) == 1 {
		return cmds[0], true
	}
	return tea.Batch(cmds...), true
}

func (m Model) steerTargets() []string {
	scheduler := loop.ScheduleTaskKey()
	targets := []string{scheduler}
	seen := map[string]struct{}{scheduler: {}}
	for _, session := range m.snapshot.Active {
		id := strings.TrimSpace(session.ID)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		targets = append(targets, id)
	}
	sort.Strings(targets[1:])
	return targets
}

func (m *Model) openDetail(sessionID string) {
	m.detailSession = sessionID
	m.detailScroll = 0
	m.detailAutoScroll = true
	m.detailTotalLines = 0
}

func (m Model) detailVisibleHeight() int {
	// Matches contentHeight calculation in renderLayout minus header (3 lines).
	bottomReserve := 2
	layoutHeight := m.height - bottomReserve
	if layoutHeight < 6 {
		layoutHeight = 6
	}
	contentHeight := layoutHeight - 4
	if contentHeight < 4 {
		contentHeight = 4
	}
	return contentHeight - 3
}

// countDetailLines estimates the total rendered lines for the current detail
// session events, accounting for word-wrap at the current width.
func (m Model) countDetailLines() int {
	events := m.snapshot.EventsBySession[m.detailSession]
	if len(events) == 0 {
		return 0
	}
	const prefixWidth = 8 + 2 + 10 + 2 // ts + gap + label + gap
	msgWidth := m.paneWidth() - prefixWidth
	if msgWidth < 20 {
		msgWidth = 20
	}
	total := 0
	for _, ev := range events {
		total += len(wrapText(ev.Body, msgWidth))
	}
	return total
}

// navigateActor cycles through active sessions by direction (-1 prev, +1 next).
// When not in detail view, opens the first (or last) active session.
func (m *Model) navigateActor(direction int) {
	sessions := m.snapshot.Active
	if len(sessions) == 0 {
		return
	}
	if m.detailSession == "" {
		if direction > 0 {
			m.openDetail(sessions[0].ID)
		} else {
			m.openDetail(sessions[len(sessions)-1].ID)
		}
		return
	}
	current := -1
	for i, s := range sessions {
		if s.ID == m.detailSession {
			current = i
			break
		}
	}
	if current == -1 {
		m.openDetail(sessions[0].ID)
		return
	}
	next := current + direction
	if next < 0 {
		next = len(sessions) - 1
	} else if next >= len(sessions) {
		next = 0
	}
	m.openDetail(sessions[next].ID)
}

func (m *Model) findSessionForQueueItem(queueItemID string) string {
	// Session IDs are prefixed with the queue item ID (e.g., "execute-1-fix-bug-...").
	for _, s := range m.snapshot.Sessions {
		if strings.HasPrefix(s.ID, queueItemID+"-") || s.ID == queueItemID {
			return s.ID
		}
	}
	return ""
}

func (m Model) refresh() tea.Cmd { return m.refreshSnapshot(false) }
func (m Model) refreshSnapshot(activityOpen bool) tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		snap, err := m.client.load(m.detailSession)
		if err == nil {
			snap.History = loadArchive(m.runtimeDir, m.snapshot.History, snap)
			auditTrees(m.runtimeDir, &snap)
			if activityOpen {
				snap.supplementActivity(m.runtimeDir)
			}
		}
		return snapshotMsg{snapshot: snap, err: err}
	}
}

func tickCmd(interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func shimmerCmd() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg {
		return shimmerMsg{}
	})
}

func sendControlCmd(runtimeDir string, now func() time.Time, client *Client, cmd loop.ControlCommand) tea.Cmd {
	return func() tea.Msg {
		action := cmd.Action
		if strings.TrimSpace(action) == "" {
			action = "unknown"
		}
		cmd.Action = action
		cmd.At = now().UTC()
		cmd.ID = fmt.Sprintf("tui-%d", cmd.At.UnixNano())
		if client != nil {
			return controlResultMsg{command: cmd, action: action, err: client.send(cmd)}
		}
		if action == "merge" {
			if reason := rootMergeBlock(filepath.Dir(runtimeDir)); reason != "" {
				return controlResultMsg{action: action, err: errors.New(reason)}
			}
		}
		if dispatchAction(action) {
			return controlResultMsg{command: cmd, action: action, err: reviewError()}
		}
		path := filepath.Join(runtimeDir, "control.ndjson")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return controlResultMsg{action: action, err: fmt.Errorf(tr("创建控制目录失败：%w", "Cannot create control directory: %w"), err)}
		}
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return controlResultMsg{action: action, err: fmt.Errorf(tr("打开控制文件失败：%w", "Cannot open control file: %w"), err)}
		}
		defer file.Close()

		line, err := json.Marshal(cmd)
		if err != nil {
			return controlResultMsg{action: action, err: fmt.Errorf(tr("编码控制命令失败：%w", "Cannot encode control command: %w"), err)}
		}
		if _, err := file.Write(append(line, '\n')); err != nil {
			return controlResultMsg{action: action, err: fmt.Errorf(tr("追加控制命令失败：%w", "Cannot append control command: %w"), err)}
		}
		return controlResultMsg{action: action}
	}
}

func (m Model) confirmLabel() string {
	op := map[string]string{"merge": tr("合并", "Merge"), "reject": tr("拒绝并移除工作树", "Reject and remove worktree"), "request-changes": tr("返工，输入修改要求", "Request changes, enter feedback")}[m.confirm]
	return fmt.Sprintf(tr("%s %s  %s  Enter 确认 · Esc 取消", "%s %s  %s  Enter Confirm · Esc Cancel"), op, m.review.OrderID, m.feedback)
}
func (m Model) confirmReview(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.Code {
	case tea.KeyEsc:
		m.confirm = ""
	case tea.KeyEnter:
		if m.confirm == "request-changes" && strings.TrimSpace(m.feedback) == "" {
			return m, nil
		}
		action, r := m.confirm, m.review
		m.confirm = ""
		if m.err != nil {
			return m, nil
		}
		return m, func() tea.Msg {
			items, err := loop.ReadPendingReview(m.runtimeDir)
			if err != nil {
				return controlResultMsg{action: action, err: err}
			}
			for _, cur := range items {
				if cur.OrderID == r.OrderID && cur.SessionID == r.SessionID && cur.StageIndex == r.StageIndex && cur.WorktreeName == r.WorktreeName && cur.WorktreePath == r.WorktreePath {
					if action == "merge" && m.client != nil {
						store, e := storeFor(m.runtimeDir)
						if e != nil {
							return controlResultMsg{action: action, err: e}
						}
						run, e := store.load()
						if e != nil {
							return controlResultMsg{action: action, err: e}
						}
						if !run.reviewMatches(cur.OrderID, cur.SessionID, cur.Provider) {
							return controlResultMsg{action: action, err: errors.New(tr("执行会话或独立审核已变化", "Worker session or independent review changed"))}
						}
						if note, blocked := run.mergeWarning(r.OrderID, m.reviewTree.Head); blocked {
							return controlResultMsg{action: action, err: errors.New(note)}
						}
					}
					if action == "reject" || action == "request-changes" {
						if !matchesTree(filepath.Dir(m.runtimeDir), cur, m.reviewTree) || m.reviewTree.audit.dirty() || m.reviewTree.audit.Problem != "" {
							return controlResultMsg{action: action, err: errors.New(tr("已保留工作树。请先保存改动并重新审核", "Worktree preserved. Save changes and reopen review"))}
						}
					}
					if action == "merge" || action == "reject" || action == "request-changes" {
						if err := checkReviewTree(m.runtimeDir, m.reviewTree); err != nil {
							return controlResultMsg{action: action, err: err}
						}
					}
					if action == "merge" {
						if err := requireVerification(filepath.Dir(m.runtimeDir), cur, m.reviewTree, m.reviewContract); err != nil {
							return controlResultMsg{action: action, err: err}
						}
					}
					return sendControlCmd(m.runtimeDir, m.now, m.client, loop.ControlCommand{Action: action, OrderID: r.OrderID, Prompt: m.feedback})()
				}
			}
			return controlResultMsg{action: action, err: errors.New(tr("待审任务已变化，请重新选择", "Review changed. Select it again."))}
		}
	case tea.KeyBackspace:
		if a := []rune(m.feedback); len(a) > 0 {
			m.feedback = string(a[:len(a)-1])
		}
	default:
		if m.confirm == "request-changes" {
			m.feedback += k.Text
		}
	}
	return m, nil
}
