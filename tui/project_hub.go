package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type ProjectHub struct {
	quota                 quotaMotion
	routes                *routeEditor
	expiry                time.Time
	imports               importState
	resources             *resourceBook
	tab                   int
	cursor                hubKey
	external              []hubTask
	target                *HubTarget
	picker                projectPicker
	width, height, offset int
	notice                string
	selected              string
}

func NewProjectHub(dir string) (*ProjectHub, error) {
	history, _, err := readProjects()
	if err != nil {
		return nil, err
	}
	items, err := discoverProjects(dir, history)
	if err != nil {
		return nil, err
	}
	return &ProjectHub{picker: projectPicker{open: true, items: items}, width: 80, height: 24}, nil
}

// Projects puts the explicit selection first for cycleProjects. Quit has no target.
func (h *ProjectHub) Projects() []string {
	if h.selected == "" {
		return nil
	}
	roots := []string{h.selected}
	for _, item := range h.picker.items {
		if item.Root != h.selected {
			roots = append(roots, item.Root)
		}
	}
	return roots
}

func (h *ProjectHub) Init() tea.Cmd {
	p := &h.picker
	if p.pending != 0 || len(p.items) == 0 {
		return nil
	}
	p.seq++
	p.next = 0
	return p.probes()
}

func (h *ProjectHub) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	p := &h.picker
	switch v := msg.(type) {
	case quotaTick:
		return h, h.advanceQuota(v, time.Now())
	case importTick:
		return h, h.watchTick(v)
	case forecastExpiry:
		if v.at.Equal(h.expiry) {
			h.expiry = time.Time{}
			return h, h.scheduleExpiry(time.Now())
		}
	case importResult:
		motion := h.finishImport(v)
		if v.resources {
			return h, tea.Batch(motion, h.scheduleExpiry(time.Now()))
		}
	case tea.WindowSizeMsg:
		h.width, h.height = max(1, v.Width), max(1, v.Height)
		h.offset = 0
		if h.quota.bars != nil && h.quotaInterval() != h.quota.interval {
			h.quota.stop()
		}
		h.trimQuotaMotion()
		if h.resources != nil && h.resources.scroll > 0 && h.height >= minRows && h.width >= minCols {
			h.clampResourceScroll()
		}
	case projectResult:
		cmd := p.apply(v)
		if h.tab > 0 && h.tab < 4 && h.cursor == (hubKey{}) {
			h.move(0)
		}
		return h, cmd
	case projectRefresh:
		if int(v) == p.seq {
			return h, h.Init()
		}
	case tea.PasteMsg:
		if h.routes != nil && h.routes.open && h.routes.edit {
			h.routes.insert(v.Content)
		}
	case tea.KeyPressMsg:
		key := v.String()
		if h.routes != nil && h.routes.open && key != "ctrl+c" {
			if key == "esc" || h.width >= minCols && h.height >= minRows {
				h.routes.key(key, v.Text)
			}
			return h, nil
		}
		if h.tab == 4 && key == "e" && h.routes != nil {
			h.quota.stop()
			h.openRoutes()
			return h, nil
		}
		h.notice = ""
		if key == "q" || key == "esc" || key == "ctrl+c" {
			return h, tea.Quit
		}
		if h.width < minCols || h.height < minRows {
			return h, nil
		}
		switch key {
		case "tab", "shift+tab", "1", "2", "3", "4", "5":
			n := 4
			if h.resources != nil {
				n++
			} else if key == "5" {
				return h, nil
			}
			switch key {
			case "tab":
				h.tab = (h.tab + 1) % n
			case "shift+tab":
				h.tab = (h.tab + n - 1) % n
			default:
				h.tab = int(key[0] - '1')
			}
			if h.tab != 4 {
				h.quota.stop()
			}
			h.offset = 0
			h.move(0)
			return h, nil
		case "w":
			return h, h.toggleWatch()
		case "r":
			if h.tab == 4 {
				return h, h.refreshImport(true)
			}
			if h.tab == 2 && h.imports.needs != "" {
				return h, tea.Batch(h.Init(), h.refreshImport(false))
			}
			return h, h.Init()
		}
		if h.tab == 4 {
			h.resourceKey(key)
			h.trimQuotaMotion()
			return h, nil
		}
		if h.tab != 0 {
			return h, h.taskKey(key)
		}
		if len(p.items) == 0 {
			return h, nil
		}
		item := &p.items[p.pos]
		switch key {
		case "j", "down":
			p.pos = min(len(p.items)-1, p.pos+1)
		case "k", "up":
			p.pos = max(0, p.pos-1)
		case "g", "home":
			p.pos = 0
		case "G", "end":
			p.pos = len(p.items) - 1
		case "right":
			h.offset = max(0, min(h.offset+h.pathStep(), ansi.StringWidth(one(item.Root))-h.detailWidth()))
			return h, nil
		case "left":
			h.offset = max(0, h.offset-h.pathStep())
			return h, nil
		case "s", "*":
			err := updateProjects(func(history *projectHistory) {
				history.Stars = slices.DeleteFunc(history.Stars, func(s string) bool { return s == item.Root })
				if !item.Starred {
					history.Stars = append([]string{item.Root}, history.Stars...)
				}
			})
			if err != nil {
				h.notice = tr("收藏保存失败", "Cannot save favorite")
			} else {
				item.Starred = !item.Starred
			}
		case "enter":
			if !item.Loading && !item.Offline && configuredProject(item.Root) {
				h.selected = item.Root
				return h, tea.Quit
			}
		}
		h.offset = 0
	}
	return h, nil
}

func (h *ProjectHub) View() tea.View {
	if h.width < minCols || h.height < minRows {
		v := tea.NewView(fill(tr("请放大至 28×10", "Resize to 28×10"), h.width))
		v.AltScreen = true
		return v
	}
	if h.tab == 4 {
		if h.routes != nil && h.routes.open {
			return h.routes.view(h.width, h.height)
		}
		return h.resourceView()
	}
	if h.tab != 0 {
		return h.taskView()
	}
	p := h.picker
	footer := tr("↑↓ 选 ←→ 路径 s 收藏 r 刷新 q 退出", "↑↓ Pick  ←→ Path  s Star  r Refresh  q Quit")
	if h.width < 44 {
		footer = tr("↑↓ 选 ←→ s 收藏 r 刷新 q 退", "↑↓ ←→ s Star r Reload q Quit")
	}
	if len(p.items) == 0 {
		return h.page([]string{blue.Render(tr("项目中心", "Projects")), tr("未发现 .noodle.toml", "No .noodle.toml found")}, tr("Tab 切页  q 退出", "Tab Pages  q Quit"))
	}
	online, running, reviews, alerts := 0, 0, 0, 0
	for _, item := range p.items {
		if !item.Loading && !item.Offline {
			online++
			running += item.Running
			reviews += item.Reviews
			alerts += item.Alerts
		}
	}

	head := []string{
		blue.Render(fmt.Sprintf(tr("项目中心  在线 %d/%d", "Projects  Online %d/%d"), online, len(p.items))),
		fmt.Sprintf(tr("运行 %d  待审 %d  告警 %d", "Run %d  Rev %d  Alerts %d"), running, reviews, alerts),
	}
	item := p.items[p.pos]
	detail := fmt.Sprintf(tr("工单 %d 运行 %d 待审 %d !%d", "Jobs %d Run %d Rev %d !%d"), item.Orders, item.Running, item.Reviews, item.Alerts)
	if item.Loading {
		detail = tr("读取中", "Loading")
	} else if item.Offline {
		detail = tr("调度器离线", "Scheduler offline")
	}

	note := tr("Enter 仅打开可信项目", "Enter only if trusted")
	if h.notice != "" {
		note = warnStyle.Render(h.notice)
	}
	details := []string{detail, h.pathLine(item.Root), note}
	if h.split() {
		details = append([]string{blue.Render(one(filepath.Base(item.Root)))}, details...)
	}
	return h.columns(head, len(p.items), p.pos, func(i, w int) string {
		return projectHubRow(p.items[i], i == p.pos, w)
	}, details, footer)
}

func (h *ProjectHub) split() bool { return h.width >= 80 }
func (h *ProjectHub) detailWidth() int {
	if h.split() {
		return h.width - h.width/2 - 3
	}
	return h.width
}

// Overlap pages so a wide character crossing the boundary remains readable.
func (h *ProjectHub) pathStep() int { return max(1, min(h.width/2, h.detailWidth()-2)) }

func (h *ProjectHub) pathLine(root string) string {
	return ansi.Cut(one(root), h.offset, h.offset+h.detailWidth())
}

func hubFrame(lines []string, footer string, w, height int) tea.View {
	out := make([]string, height)
	for i := range out {
		var line string
		if i < len(lines) {
			line = lines[i]
		}
		if i == height-1 {
			line = blue.Render(footer)
		}
		out[i] = fill(line, w)
	}
	v := tea.NewView(strings.Join(out, "\n"))
	v.AltScreen = true
	return v
}

func (h *ProjectHub) page(body []string, footer string) tea.View {
	return hubFrame(append([]string{h.tabs()}, body...), footer, h.width, h.height)
}

func (h *ProjectHub) columnWindow(headers, count, pos, details int) (int, int, int) {
	available := h.height - 2 - headers
	w, n := h.width, available
	if h.split() {
		w = h.width / 2
	} else {
		n = min(count, max(0, available-details))
	}
	start := max(0, min(pos-n/2, count-n))
	return w, start, n
}

// Keep the list cursor visible while reserving the last row for shortcuts.
func (h *ProjectHub) columns(head []string, count, pos int, row func(int, int) string, details []string, footer string) tea.View {
	w, start, n := h.columnWindow(len(head), count, pos, len(details))
	for i := 0; i < n; i++ {
		var line string
		if start+i < count {
			line = row(start+i, w)
		}
		if h.split() {
			line = fill(line, w) + muted.Render(" │ ")
			if i < len(details) {
				line += details[i]
			}
		}
		head = append(head, line)
	}
	if !h.split() {
		if count > 0 && len(head)+len(details) < h.height-2 {
			head = append(head, muted.Render(strings.Repeat("─", w)))
		}
		head = append(head, details...)
	}
	return h.page(head, footer)
}
