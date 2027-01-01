package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Map visual positions to the existing page IDs, retaining selection and
// the original scheduler, confirmation and review code paths.
var studioPages = []int{0, 1, 3, 4, 2}

type studioState struct {
	on           bool
	menu, filter string
	pos          int
	docs         []row
}

func (w *Workspace) EnableStudio() {
	w.studio = studioState{on: true, docs: projectDocs(filepath.Dir(w.runtimeDir))}
	w.switchTo(0)
}
func (w Workspace) showPhoneBar() bool {
	return w.compactTerminal() && !w.tooSmall() && !w.searching && w.patch == "" &&
		w.err == nil && w.statusLine == "" && !w.deletePending && !w.quitPending &&
		w.confirm == "" && !w.steerOpen && !(w.graphOpen() && w.freshBoard())
}
func (w Workspace) navHeight() int {
	if !w.studio.on || w.height < 12 || w.confirm != "" || w.steerOpen {
		return 0
	}
	if w.height < 18 {
		return 1
	}
	return 2
}
func studioNames() []string {
	return []string{tr("工作台", "Board"), tr("工作流", "Workflow"), tr("实验室", "Lab"), tr("知识库", "Knowledge"), tr("审核", "Review")}
}
func (w Workspace) navLabels() []string {
	names := studioNames()
	if w.width < 54 {
		names = []string{tr("工作", "Run"), tr("流程", "Flow"), tr("实验", "Lab"), tr("知识", "Docs"), tr("审核", "Rev")}
	}
	for i, s := range names {
		names[i] = fmt.Sprintf("%d %s", i+1, s)
	}
	if w.width < 40 {
		for i := range names {
			if studioPages[i] != w.page {
				names[i] = fmt.Sprintf("[%d]", i+1)
			}
		}
	}
	return names
}
func (w Workspace) navigation() []string {
	var out []string
	if w.navHeight() == 2 {
		stats := fmt.Sprintf(tr(" %d运行 %d待审", " %d live %d review"), len(w.snapshot.Active), len(w.snapshot.PendingReviews))
		badge := w.alertCount()
		if w.width-ansi.StringWidth(badge)-ansi.StringWidth(stats) < 10 {
			stats = ""
		}
		out = append(out, fill(titleStyle.Render("LazyNoodle")+" "+one(w.project())+" → "+one(w.snapshot.Branch), w.width-ansi.StringWidth(stats)-ansi.StringWidth(badge))+blue.Render(stats)+badge)
	}
	if w.navHeight() > 0 {
		var s string
		for i, label := range w.navLabels() {
			if studioPages[i] == w.page {
				s += selectedRow.Render(label)
			} else {
				s += muted.Render(label)
			}
			s += " "
		}
		out = append(out, fill(s, w.width))
	}
	return out
}
func (w *Workspace) navClick(x int) {
	for i, label := range w.navLabels() {
		x -= ansi.StringWidth(label) + 1
		if x < 0 {
			w.studioKey(fmt.Sprint(i + 1))
			return
		}
	}
}
func (w *Workspace) openTask() {
	if w.studio.on {
		w.openMenu("new")
		return
	}
	w.taskEditor.OpenNew()
}
func (w *Workspace) studioKey(key string) bool {
	i := slices.Index(studioPages, w.page)
	switch key {
	case "tab":
		i = (i + 1) % 5
	case "shift+tab":
		i = (i + 4) % 5
	case "1", "2", "3", "4", "5":
		i = int(key[0] - '1')
	case "ctrl+p":
		w.openMenu("commands")
		return true
	case "n":
		w.openTask()
		return true
	case "/":
		if w.page != 4 {
			return false
		}
		w.searching = true
		w.beforeSearch = w.query[4]
		w.zoom = false
		w.focus = false
		return true
	case "esc":
		if w.focus || w.logs || w.zoom || w.query[w.page] != "" {
			return false
		}
		i = 0
	default:
		return false
	}
	if i == 1 {
		w.tabs[1] = 0
		w.query[1] = ""
		w.graph.dx = 0
		w.graph.dy = 0
	}
	w.switchTo(studioPages[i])
	return true
}
func (w *Workspace) openMenu(name string) {
	w.studio.menu = name
	w.studio.filter = ""
	w.studio.pos = 0
}

type studioItem struct{ label, key string }

func (w Workspace) menuItems() []studioItem {
	a := []studioItem{{tr("单任务", "Single"), "single"}, {tr("团队规划", "Team"), "team"}, {tr("只读发版检查", "Release audit"), "audit"}}
	if w.studio.menu == "new" {
		a = append(a, studioItem{tr("工单池 · b", "Work pool · b"), "pool"})
	}
	if w.studio.menu == "commands" {
		names := studioNames()
		if !w.studio.on {
			for i, p := range order {
				names[i] = views(p)[0]
			}
		}
		for i, s := range names {
			a = append(a, studioItem{s, fmt.Sprint(i + 1)})
		}
		a = append(a, studioItem{tr("工单池 · b", "Work pool · b"), "pool"}, studioItem{tr("验收队列 · v", "Verification queue · v"), "checks"}, studioItem{tr("查看告警", "Alerts"), "alerts"}, studioItem{tr("用量趋势", "Usage trends"), "trends"}, studioItem{tr("偏好设置", "Settings"), "settings"}, studioItem{tr("帮助", "Help"), "help"})
	}
	return slices.DeleteFunc(a, func(v studioItem) bool {
		return !matchesCommand(v.label+" "+v.key, w.studio.filter)
	})
}
func (w Workspace) menuScreen() string {
	a := w.menuItems()
	h := min(w.height-5, max(1, len(a)))
	width := w.modalWidth()
	first := max(0, w.studio.pos-h+1)
	var lines []string
	for i := first; i < min(len(a), first+h); i++ {
		label := fill(" "+a[i].label, width-3)
		if i == w.studio.pos {
			label = selectedRow.Render(label)
		}
		lines = append(lines, label)
	}
	if len(a) == 0 {
		lines = []string{tr(" 无匹配", " No matches")}
	}
	header := tr("新建任务", "New mission")
	if w.studio.menu == "commands" {
		header = tr("命令", "Commands") + " /" + one(w.studio.filter) + "▏"
	}
	w.studio.menu = ""
	return w.overlay(panelFrame("─ "+header+" ", "", lines, width, h+2, true), width, tr("↑↓ 选择  Enter 打开  Esc 返回", "↑↓ Select  Enter Open  Esc Back"))
}
func (w *Workspace) menuInput(msg tea.Msg) bool {
	a := w.menuItems()
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		switch msg.(type) {
		case tea.MouseClickMsg:
			m := tea.Mouse(msg.(tea.MouseClickMsg))
			if m.Button != tea.MouseLeft {
				return true
			}
			h := min(w.height-5, max(1, len(a)))
			x := (w.width - w.modalWidth()) / 2
			i := m.Y - (w.height-1-h-2)/2 - 1
			if m.X <= x || m.X >= x+w.modalWidth()-1 || i < 0 || i >= h {
				w.studio.menu = ""
				return true
			}
			if len(a) > 0 {
				w.studio.pos = max(0, w.studio.pos-h+1) + i
				return w.menuInput(tea.KeyPressMsg{Code: tea.KeyEnter})
			}
			return true
		case tea.MouseWheelMsg:
			if msg.(tea.MouseWheelMsg).Button == tea.MouseWheelUp {
				w.studio.pos = max(0, w.studio.pos-1)
			} else {
				w.studio.pos = max(0, min(len(a)-1, w.studio.pos+1))
			}
			return true
		case tea.PasteMsg:
			if w.studio.menu == "commands" {
				w.studio.filter = one(msg.(tea.PasteMsg).Content)
				w.studio.pos = 0
			}
			return true
		}
		return false
	}
	switch k.String() {
	case "esc", "ctrl+c":
		w.studio.menu = ""
	case "up", "shift+tab":
		w.studio.pos = max(0, w.studio.pos-1)
	case "down", "tab":
		w.studio.pos = max(0, min(len(a)-1, w.studio.pos+1))
	case "enter":
		if len(a) == 0 {
			return true
		}
		choice := a[w.studio.pos].key
		w.studio.menu = ""
		switch choice {
		case "single":
			w.taskEditor.OpenNew()
		case "team", "audit":
			if w.team != nil && w.team.Phase < finished {
				w.teamOpen = true
				return true
			}
			w.taskEditor.OpenNew()
			w.taskEditor.plan = choice
		case "pool":
			w.openWork()
		case "checks":
			w.openChecks()
		case "trends":
			w.dev.trends = true
		case "settings":
			w.showSettings()
		case "alerts":
			w.monitor = &monitor{}
		case "help":
			w.help = true
			w.quickStart = false
			w.helpScroll = 0
		default:
			if w.studio.on {
				w.studioKey(choice)
			} else {
				w.switchTo(order[choice[0]-'1'])
			}
		}
	default:
		if w.studio.menu == "new" {
			if k.String() == "j" {
				w.studio.pos = min(len(a)-1, w.studio.pos+1)
			}
			if k.String() == "k" {
				w.studio.pos = max(0, w.studio.pos-1)
			}
		} else {
			if k.Code == tea.KeyBackspace {
				w.studio.filter = dropLastRune(w.studio.filter)
			} else {
				w.studio.filter += k.Text
			}
			w.studio.pos = 0
		}
	}
	return true
}

// Load a bounded snapshot at attach time. Ignore symlinks, devices and
// files outside the project. No model or remote memory access.
func projectDocs(dir string) []row {
	var out []row
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	for _, path := range []string{"AGENTS.md", "README.md", "wiki/index.md", "docs/README.md"} {
		st, err := root.Lstat(path)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		f, err := root.Open(path)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, 65537))
		f.Close()
		if err != nil || len(b) == 0 {
			continue
		}
		if len(b) > 65536 {
			b = append(b[:65536], []byte("\n…")...)
		}
		r := entry(record{Title: path, Body: plain(strings.ToValidUTF8(string(b), "�")), State: "doc"})
		r.key = "doc:" + path
		out = append(out, r)
	}
	return out
}
func (w Workspace) knowledge() []row {
	original := w
	original.studio.on = false
	out := append(original.allItems(4), w.studio.docs...)
	for _, r := range w.snapshot.History.Records {
		if strings.TrimSpace(r.Body) == "" {
			continue
		}
		x := entry(record{Title: one(r.Title), Body: r.Body, Agent: r.Agent, State: "doc", Started: r.Started})
		x.key = "report:" + r.ID
		out = append(out, x)
	}
	return out
}
func (w Workspace) runStats(r row, width int) []string {
	var times []int64
	var peak int64
	for _, v := range w.snapshot.History.Records {
		if v.Seconds <= 0 || r.Agent != "" && v.Agent != r.Agent {
			continue
		}
		times = append(times, v.Seconds)
		peak = max(peak, v.Seconds)
		if len(times) >= min(24, width-4) {
			break
		}
	}
	out := []string{blue.Render(tr("归档会话 · 实际上报", "Archived sessions · reported"))}
	if peak > 0 {
		var spark strings.Builder
		levels := []rune("▁▂▃▄▅▆▇█")
		for i := len(times) - 1; i >= 0; i-- {
			spark.WriteRune(levels[int(float64(times[i])/float64(peak)*7)])
		}
		out = append(out, successStyle.Render(spark.String())+" "+tr("耗时 · 峰值 ", "Duration · peak ")+durationLabel(peak))
	}
	if r.group == "" {
		spend, tokens := "—", "—"
		if r.ReportedUSD > 0 {
			spend = fmt.Sprintf("$%.4f", r.ReportedUSD)
		}
		if r.ReportedTokens > 0 {
			tokens = fmt.Sprint(r.ReportedTokens)
		}
		out = append(out, "Tokens "+tokens+" · USD "+spend)
	}
	return out
}

// Match ordered runes, so both "wfl" and "工流" find Workflow.
func matchesCommand(label, query string) bool {
	rest := strings.ToLower(label)
	for _, r := range strings.ToLower(strings.TrimSpace(query)) {
		if r == ' ' {
			continue
		}
		_, tail, ok := strings.Cut(rest, string(r))
		if !ok {
			return false
		}
		rest = tail
	}
	return true
}
