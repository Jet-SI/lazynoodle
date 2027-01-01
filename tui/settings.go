package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/BurntSushi/toml"
	"github.com/charmbracelet/x/ansi"
)

// Defaults are captured at startup. Never reinterpret a running task or draft.
type Defaults struct {
	Palette  string    `toml:"palette"`
	Keys     [7]string `toml:"keys"`
	Language string    `toml:"language"`
	Agent    string    `toml:"agent"`
	Model    string    `toml:"model"`
}

var languages = []string{"", "auto", "zh", "en"}
var agents = []string{"", "codex", "claude", "agy"}
var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,127}$`)

func (d Defaults) valid() bool {
	return d.validAppearance() && slices.Contains(languages, d.Language) && slices.Contains(agents, d.Agent) && (d.Model == "" || d.Agent != "" && modelID.MatchString(d.Model))
}

func (d Defaults) Route(agent, model string) (string, string) {
	if agent == "" && model == "" {
		agent = d.Agent
	}
	if agent == "" {
		agent = "codex"
	}
	if model == "" && agent == d.Agent {
		model = d.Model
	}
	if model == "" {
		model = "default"
	}
	return agent, model
}

func ReadDefaults() (Defaults, error) {
	s, err := openSettings()
	return s.d, err
}

type settings struct {
	capturing          bool
	inherited          map[string]string
	d                  Defaults
	file               string
	original           []byte
	width, height, pos int
	editing            bool
	draft, notice      string
}

func openSettings() (settings, error) {
	s := settings{inherited: fileKeys}
	dir, err := configDir()
	if err != nil {
		return s, err
	}
	if !filepath.IsAbs(dir) {
		return s, errors.New(tr("配置目录必须为绝对路径", "Use an absolute config directory"))
	}
	s.file = filepath.Join(dir, "defaults.toml")
	info, err := os.Lstat(s.file)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if !info.Mode().IsRegular() {
		return s, errors.New(tr("defaults.toml 需要普通文件", "defaults.toml must be a regular file"))
	}
	s.original, err = os.ReadFile(s.file)
	if err != nil {
		return s, err
	}
	// Accept the retired layout field when reading older preferences.
	var saved struct {
		Defaults
		Studio bool `toml:"studio"`
	}
	meta, err := toml.Decode(string(s.original), &saved)
	s.d = saved.Defaults
	if err != nil || len(meta.Undecoded()) != 0 || !s.d.valid() {
		return s, fmt.Errorf(tr("请检查设置文件 %q", "Check settings file %q"), s.file)
	}
	return s, nil
}

func (s *settings) save() error {
	if _, err := s.d.mergedKeys(s.inherited); err != nil {
		return err
	}
	if !s.d.valid() {
		return errors.New(tr("请检查模型名称", "Check model ID"))
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.file), ".defaults-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = toml.NewEncoder(f).Encode(s.d)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	next, err := os.ReadFile(f.Name())
	if err != nil {
		return err
	}
	cur, err := openSettings()
	if err != nil || cur.file != s.file || !bytes.Equal(cur.original, s.original) || (cur.original == nil) != (s.original == nil) {
		return errors.New(tr("文件已变更，请重新打开", "File changed. Reopen."))
	}
	if err = os.Rename(f.Name(), s.file); err == nil {
		s.original = next
	}
	return err
}

func (s *settings) change(delta int) {
	cycle := func(values []string, current string) string {
		return values[(slices.Index(values, current)+delta+len(values))%len(values)]
	}
	switch s.pos {
	case 0:
		s.d.Language = cycle(languages, s.d.Language)
	case 1:
		s.d.Agent = cycle(agents, s.d.Agent)
		s.d.Model = ""
	case 3:
		s.d.Palette = cycle(palettes, s.d.Palette)
	default:
		s.capturing = true
	case 2:
		if s.d.Agent == "" {
			s.notice = tr("请先选择 Agent", "Choose an agent first")
			return
		}
		s.editing = true
		s.draft = s.d.Model
	}
}

const settingsHeight = 9
const firstKeyRow = 4

func (s settings) boxWidth() int { return min(s.width, 56) }
func (s *settings) input(msg tea.Msg) bool {
	if s.width < minCols || s.height < minRows {
		return false
	}
	key, text := "", ""
	switch m := msg.(type) {
	case tea.MouseClickMsg:
		x := m.X - (s.width-s.boxWidth())/2
		y := m.Y - (s.height-1-settingsHeight)/2 - 1
		if m.Button != tea.MouseLeft || x <= 0 || x >= s.boxWidth()-1 {
			return false
		}
		if y == 6 && x >= 11 && x < 20 {
			key = "esc"
		} else if y == 6 && x <= 7 {
			if s.capturing {
				return false
			}
			if s.editing {
				key = "enter"
			} else {
				key = "s"
			}
		} else if !s.capturing && !s.editing && y >= 0 && y < 4 {
			s.pos = s.offset() + y
			key = "right"
		} else {
			return false
		}
	case tea.KeyPressMsg:
		key = m.String()
		text = m.Text
	case tea.PasteMsg:
		text = m.Content
	default:
		return false
	}
	s.notice = ""
	if s.capturing {
		s.captureKey(key)
		return false
	}
	if s.editing {
		switch key {
		case "esc":
			s.editing = false
		case "enter":
			s.d.Model = s.draft
			s.editing = false
		case "ctrl+u":
			s.draft = ""
		case "backspace", "ctrl+h":
			if len(s.draft) > 0 {
				s.draft = s.draft[:len(s.draft)-1]
			}
		default:
			if text != "" {
				if !modelID.MatchString(s.draft + text) {
					s.notice = tr("模型 ID 无效", "Invalid model ID")
				} else {
					s.draft += text
				}
			}
		}
		return false
	}
	count := firstKeyRow + len(keyNames)
	switch key {
	case "esc", "q", "f9":
		return true
	case "up", "k", "shift+tab":
		s.pos = (s.pos + count - 1) % count
	case "down", "j", "tab":
		s.pos = (s.pos + 1) % count
	case "left", "h":
		s.change(-1)
	case "right", "l", "enter":
		s.change(1)
	case "s":
		if err := s.save(); err != nil {
			s.notice = err.Error()
		} else {
			s.notice = tr("已保存，重启后生效", "Saved. Restart to apply.")
		}
	}
	return false
}

func (s settings) render() ([]string, string) {
	w := s.boxWidth()
	labels := []string{tr("语言", "Language"), "Agent", tr("模型", "Model")}
	values := []string{s.d.Language, s.d.Agent, s.d.Model}
	if values[0] == "" {
		values[0] = tr("继承", "Inherit")
	}
	if values[1] == "" {
		values[1] = tr("项目默认", "Project")
	}
	if values[2] == "" {
		values[2] = "default"
	}
	tips := []string{tr("命令行语言优先", "CLI language wins"), tr("项目优先，切换清空模型", "Project wins. Resets ID."), tr("仅用于所选 Agent", "Only for selected agent")}
	footer := tr("↑↓ 选择  ←→ 修改  Esc 返回", "↑↓ Move  ←→ Edit  Esc Back")
	if s.editing {
		values[2] = ansi.TruncateLeft(s.draft, max(0, len(s.draft)-(w-16)), "") + "▏"
		tips[2] = tr("Ctrl+U 清空", "Ctrl+U Clear")
		footer = tr("Enter 确定  Esc 取消", "Enter Apply  Esc Cancel")
	}
	palette := s.d.Palette
	if palette == "" {
		palette = tr("继承", "Inherit")
	}
	labels = append(labels, tr("主题", "Theme"))
	values = append(values, palette)
	tips = append(tips, tr("←→ 切换配色", "←→ Cycle colors"))
	for i, label := range []string{tr("新建", "New"), tr("日志", "Logs"), tr("搜索", "Search"), tr("差异", "Diff"), tr("上一页", "Previous"), tr("下一页", "Next"), tr("帮助", "Help")} {
		labels = append(labels, label)
		values = append(values, s.displayKey(i))
		tips = append(tips, tr("Enter 改键", "Enter to rebind"))
	}
	if s.capturing {
		values[s.pos] = "▏"
		tips[s.pos] = tr("按键或退格还原", "Key or Backspace to reset")
		footer = tr("Esc 取消", "Esc Cancel")
	}
	var lines []string
	for i := s.offset(); i < s.offset()+4; i++ {
		label := labels[i]
		row := " " + fill(label, 10) + values[i]
		if s.pos == i {
			row = selectedRow.Render(fill(row, w-2))
		}
		lines = append(lines, row)
	}
	note := tips[s.pos]
	if s.notice != "" {
		note = s.notice
	}
	action := blue.Render(tr(" s 保存   Esc 返回", " s Save   Esc Back"))
	if s.editing {
		action = blue.Render(tr(" Enter    Esc 取消", " Enter    Esc Cancel"))
	}
	if s.capturing {
		action = "          Esc"
	}
	lines = append(lines, "", " "+note, action)
	return panelFrame(tr(" 偏好设置 ", " Settings "), fmt.Sprintf(" %d/%d ↓ ", s.pos+1, len(labels)), lines, w, settingsHeight, true), footer
}

func NewSettings() (tea.Model, error) { s, err := openSettings(); return &s, err }
func (s *settings) Init() tea.Cmd     { return nil }
func (s *settings) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		s.width, s.height = size.Width, size.Height
	}
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		return s, tea.Quit
	}
	if s.input(msg) {
		return s, tea.Quit
	}
	return s, nil
}
func (s *settings) View() tea.View {
	content := ansi.Truncate(tr("请放大至 28×10", "Resize to 28×10"), max(0, s.width), "")
	if s.width >= minCols && s.height >= minRows {
		box, footer := s.render()
		lines := make([]string, s.height)
		for i, line := range box {
			lines[(s.height-1-settingsHeight)/2+i] = strings.Repeat(" ", (s.width-s.boxWidth())/2) + line
		}
		lines[s.height-1] = fill(footer, s.width)
		content = strings.Join(lines, "\n")
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (w *Workspace) showSettings() {
	panel, err := openSettings()
	if err != nil {
		w.statusLine = err.Error()
		return
	}
	w.settings = &panel
}
