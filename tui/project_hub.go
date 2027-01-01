package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type ProjectHub struct {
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
	case importTick:
		return h, h.watchTick(v)
	case forecastExpiry:
		if v.at.Equal(h.expiry) {
			h.expiry = time.Time{}
			return h, h.scheduleExpiry(time.Now())
		}
	case importResult:
		h.finishImport(v)
		if v.resources {
			return h, h.scheduleExpiry(time.Now())
		}
	case tea.WindowSizeMsg:
		h.width, h.height = max(1, v.Width), max(1, v.Height)
		h.offset = 0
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
			h.offset = max(0, min(h.offset+h.width/2, ansi.StringWidth(one(item.Root))-h.width))
			return h, nil
		case "left":
			h.offset = max(0, h.offset-h.width/2)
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
	p := h.picker
	w := h.width
	var lines []string
	add := func(s string) { lines = append(lines, fill(s, w)) }
	if h.tab == 4 {
		if h.routes != nil && h.routes.open {
			return h.routes.view(h.width)
		}
		return h.resourceView()
	}
	if h.tab != 0 {
		return h.taskView()
	}
	if len(p.items) == 0 {
		add(tr("项目中心", "Projects"))
		add(tr("未发现 .noodle.toml", "No .noodle.toml found"))
		add(h.tabs())
		add(tr("q 退出", "q Quit"))
	} else {
		online, running, reviews, alerts := 0, 0, 0, 0
		for _, item := range p.items {
			if !item.Loading && !item.Offline {
				online++
				running += item.Running
				reviews += item.Reviews
				alerts += item.Alerts
			}
		}
		add(blue.Render(fmt.Sprintf(tr("项目中心  在线 %d/%d", "Projects  Online %d/%d"), online, len(p.items))))
		add(fmt.Sprintf(tr("运行 %d  待审 %d  告警 %d", "Run %d  Rev %d  Alerts %d"), running, reviews, alerts))
		visible := max(1, h.height-7)
		start := max(0, min(p.pos-visible/2, len(p.items)-visible))
		for i := start; i < min(len(p.items), start+visible); i++ {
			add(projectHubRow(p.items[i], i == p.pos, w))
		}
		item := p.items[p.pos]
		detail := fmt.Sprintf(tr("工单 %d 运行 %d 待审 %d !%d", "Jobs %d Run %d Rev %d !%d"), item.Orders, item.Running, item.Reviews, item.Alerts)
		if item.Loading {
			detail = tr("读取中", "Loading")
		} else if item.Offline {
			detail = tr("调度器离线", "Scheduler offline")
		}
		add(detail)
		add(ansi.Cut(one(item.Root), h.offset, h.offset+w))
		if h.notice != "" {
			add(warnStyle.Render(h.notice))
		} else {
			add(tr("Enter 仅打开可信项目", "Enter only if trusted"))
		}
		add(h.tabs())
		add(tr("s 收藏  r 刷新  q 退出", "s Star  r Refresh  q Quit"))
	}
	v := tea.NewView(strings.Join(lines[:min(len(lines), h.height)], "\n"))
	v.AltScreen = true
	return v
}
