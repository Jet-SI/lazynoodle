package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
	"lazynoodle/tui"
)

func interactive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

func needsWelcome(root string) bool {
	_, err := os.Lstat(filepath.Join(root, ".noodle.toml"))
	return os.IsNotExist(err)
}

const welcomeSetup = 3
const welcomeCount = welcomeSetup + 1

type welcome struct {
	en                            bool
	width, height, choice, scroll int
	path                          string
	configured, editing, quitting bool
	report                        string
}

func (w welcome) tr(zh, en string) string {
	if w.en {
		return en
	}
	return zh
}

func (w welcome) Init() tea.Cmd { return nil }

func (w welcome) reportLines() []string {
	return strings.Split(ansi.Hardwrap(w.report, max(1, w.width-2), false), "\n")
}

func (w welcome) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		w.width, w.height = m.Width, m.Height
		w.scroll = 0
		return w, nil
	case tea.KeyPressMsg:
		if m.String() == "ctrl+c" {
			w.quitting = true
			return w, tea.Quit
		}
	}
	if w.width < 28 || w.height < 10 {
		return w, nil
	}
	if w.report != "" {
		// Recovery actions only open the path editor. Never start from a report.
		next := -1
		switch m := msg.(type) {
		case tea.KeyPressMsg:
			switch m.String() {
			case "u":
				next = welcomeSetup
			case "d":
				next = 2
			case "c":
				next = 1
			}
		case tea.MouseClickMsg:
			if m.Button == tea.MouseLeft && m.Y == 1 {
				next = 2
				if w.choice == 2 {
					next = 1
				}
				if m.X >= w.setupColumn() {
					next = welcomeSetup
				}
			}
		}
		if next >= 0 {
			w.choice = next
			w.report = ""
			w.scroll = 0
			w.editing = true
			if w.choice != 2 && strings.TrimSpace(w.path) == "" {
				w.path = "."
			}
			return w, nil
		}
		delta := 0
		switch m := msg.(type) {
		case tea.MouseWheelMsg:
			if m.Button == tea.MouseWheelUp {
				delta = -3
			} else if m.Button == tea.MouseWheelDown {
				delta = 3
			}
		case tea.KeyPressMsg:
			switch m.String() {
			case "q", "esc", "left", "enter":
				w.report = ""
				w.scroll = 0
				return w, nil
			case "down", "j":
				delta = 1
			case "up", "k":
				delta = -1
			case "pgdown":
				delta = w.height - 4
			case "pgup":
				delta = 4 - w.height
			}
		case tea.MouseClickMsg:
			if m.Button == tea.MouseLeft && m.Y == w.height-1 {
				w.report = ""
				w.scroll = 0
				return w, nil
			}
		}
		w.scroll = max(0, min(w.scroll+delta, len(w.reportLines())-(w.height-3)))
		return w, nil
	}
	if w.editing {
		var text string
		switch m := msg.(type) {
		case tea.PasteMsg:
			text = m.Content
		case tea.KeyPressMsg:
			switch m.String() {
			case "esc":
				w.editing = false
				return w, nil
			case "enter":
				if strings.TrimSpace(w.path) != "" || w.choice == 2 {
					return w, tea.Quit
				}
			case "backspace", "ctrl+h":
				_, n := utf8.DecodeLastRuneInString(w.path)
				w.path = w.path[:len(w.path)-n]
			case "ctrl+u":
				w.path = ""
			default:
				text = m.Text
			}
		}
		if !strings.ContainsFunc(text, unicode.IsControl) && len(w.path)+len(text) <= 4096 {
			w.path += text
		}
		return w, nil
	}
	switch m := msg.(type) {
	case tea.MouseClickMsg:
		top, left, step := w.layout()
		y := m.Y - top - 3
		if m.Button != tea.MouseLeft || y < 0 || y >= welcomeCount*step || y%step != 0 || m.X < left || m.X >= w.width-left {
			return w, nil
		}
		w.choice = y / step
	case tea.KeyPressMsg:
		switch m.String() {
		case "esc", "q":
			w.quitting = true
			return w, tea.Quit
		case "up", "k", "shift+tab":
			w.choice = (w.choice + welcomeCount - 1) % welcomeCount
			return w, nil
		case "down", "j", "tab":
			w.choice = (w.choice + 1) % welcomeCount
			return w, nil
		case "1", "2", "3", "4":
			w.choice = int(m.String()[0] - '1')
		case "enter", "right":
		default:
			return w, nil
		}
	default:
		return w, nil
	}
	if w.choice == 0 {
		return w, tea.Quit
	}
	if (w.choice == welcomeSetup || w.configured && w.choice == 1) && w.path == "" {
		w.path = "."
	}
	w.editing = true
	return w, nil
}

func (w welcome) layout() (top, left, step int) {
	if w.report != "" {
		return 0, 1, 1
	}
	if w.height >= 14 {
		step = 2
	} else {
		step = 1
	}
	return max(0, (w.height-8-2*step)/3), max(1, (w.width-52)/2), step
}

func (w welcome) setupColumn() int { return min(w.width/2, 23) }

func (w welcome) View() tea.View {
	if w.width < 28 || w.height < 10 {
		v := tea.NewView(ansi.Truncate(w.tr("请放大至 28×10", "Resize to 28×10"), max(0, w.width), ""))
		v.AltScreen = true
		return v
	}
	brand := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ffd866"))
	active := lipgloss.NewStyle().Background(lipgloss.Color("#30374a")).Foreground(lipgloss.Color("#ffd866"))
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color("#85caff"))
	top, left, step := w.layout()
	width := w.width - 2*left
	rows := make([]string, w.height)
	put := func(i int, s string) { rows[top+i] = strings.Repeat(" ", left) + ansi.Truncate(s, width, "…") }
	put(0, brand.Render("LazyNoodle  /  "+w.tr("开始使用", "Get started")))
	footer := w.tr("↑↓ 选择  Enter 打开  q 退出", "↑↓ Select  Enter Open  q Quit")
	switch {
	case w.report != "":
		action := w.tr("d 检查", "d Check")
		if w.choice == 2 {
			action = w.tr("c 连接", "c Connect")
		}
		put(1, hint.Render(action+strings.Repeat(" ", w.setupColumn()-1-ansi.StringWidth(action))+w.tr("u 启动向导", "u Setup")))
		lines := w.reportLines()
		for i, line := range lines[w.scroll:min(len(lines), w.scroll+w.height-3)] {
			put(i+2, line)
		}
		footer = w.tr("↑↓ 滚动  Esc 返回", "↑↓ Scroll  Esc Back")
	case w.editing:
		title := w.tr("连接已有项目", "Connect to a project")
		if w.choice == 2 {
			title = w.tr("检查环境", "Check setup")
		}
		if w.choice == welcomeSetup {
			title = w.tr("初始化或启动", "Set up or start")
		}
		put(2, title)
		if w.choice == 2 {
			put(3, w.tr("留空检查当前目录", "Blank for current folder"))
		} else {
			put(3, w.tr("输入可信项目根目录", "Trusted project directory"))
		}
		put(4, hint.Render("> "+ansi.TruncateLeft(w.path, max(0, ansi.StringWidth(w.path)-width+3), "")+"▏"))
		if w.choice == welcomeSetup {
			put(6, w.tr("创建和启动分别确认", "Confirm each step"))
		} else {
			put(6, w.tr("支持 ~/ 和相对路径", "Use ~/ or relative paths"))
		}
		put(7, w.tr("Ctrl+U 清空", "Ctrl+U Clear"))
		footer = w.tr("Enter 继续  Esc 返回", "Enter Continue  Esc Back")
	default:
		if w.configured {
			put(1, w.tr("已找到 .noodle.toml", "Found .noodle.toml"))
		} else {
			put(1, w.tr("当前目录没有 .noodle.toml", "No .noodle.toml here"))
		}
		labels := []string{w.tr("离线体验", "Try offline demo"), w.tr("连接已有项目", "Connect to a project"), w.tr("检查环境", "Check setup"), w.tr("初始化或启动", "Set up or start")}
		for i, label := range labels {
			line := fmt.Sprintf("%d  %s", i+1, label)
			if i == w.choice {
				line = active.Render("› " + line)
			} else {
				line = "  " + line
			}
			put(3+i*step, line)
		}
		notes := []string{w.tr("示例数据，不会派发任务", "Sample data. No dispatch."), w.tr("仅连接已运行的调度器", "Uses a running scheduler."), w.tr("只读检查工具和配置", "Read-only diagnostics."), w.tr("可信 Git 项目，逐步确认", "Trusted Git repo. Confirm each step.")}
		put(5+3*step, notes[w.choice])
		if w.width < 34 {
			footer = w.tr("1–4 选择  q 退出", "1–4 Select  q Quit")
		}
	}
	put(w.height-1-top, hint.Render(footer))
	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func welcomePath(root, input string) (string, error) {
	path := strings.TrimSpace(input)
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return filepath.Clean(path), nil
}

func runWelcome(root string, en bool, prefs tui.Defaults) error {
	w := welcome{en: en, configured: !needsWelcome(root)}
	for {
		model, err := tea.NewProgram(w).Run()
		if err != nil {
			return err
		}
		w = model.(welcome)
		if w.quitting {
			return nil
		}
		switch w.choice {
		case 0:
			if _, err = tea.NewProgram(tui.NewTeamDemo().Interactive()).Run(); err != nil {
				return err
			}
			continue
		}
		dir, err := welcomePath(root, w.path)
		if err == nil {
			if w.choice == 2 {
				lines, _ := projectChecks(dir, en)
				w.report = ansi.Strip(strings.Join(lines, "\n"))
				w.editing = false
				continue
			}
			if w.choice == welcomeSetup {
				err = runBootstrap([]string{"up", "--project-dir", dir, "--lang", w.tr("zh", "en")})
			} else {
				_, err = attach(dir, en, 0, tui.Drafts{}, []string{dir}, prefs)
			}
			if err == nil {
				return nil
			}
		}
		w.report = ansi.Strip(err.Error())
	}
}
