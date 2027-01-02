package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"lazynoodle/loop"
	"lazynoodle/tui/components"
)

// TaskEditor is the inline task creator/editor overlay.
type TaskEditor struct {
	undoAdvice *taskChoice
	plan       string
	manual     bool
	preset     int
	open       bool
	edit       bool   // true when editing an existing item
	itemID     string // queue item ID when editing

	prompt   string
	taskType int
	model    int
	provider int
	skill    string
	field    int // active field index (0-4)
}

var (
	taskTypes = []string{"execute", "plan", "review", "reflect", "schedule"}
	models    = []string{"claude-opus-4-6", "claude-sonnet-4-6", "claude-haiku-4-5", "gpt-5.3-codex"}
	providers = []string{"claude", "codex"}
)

const (
	fieldPrompt   = 0
	fieldType     = 1
	fieldModel    = 2
	fieldProvider = 3
	fieldSkill    = 4
	fieldCount    = 5
)

// OpenNew opens the task editor in create mode.
func (e *TaskEditor) OpenNew() {
	e.undoAdvice = nil
	e.plan = ""
	e.open = true
	e.edit = false
	e.itemID = ""
	e.manual = false
	e.preset = 0
	e.prompt = ""
	e.taskType = 0
	e.model = 0
	e.provider = 0
	e.skill = ""
	e.field = 0
	e.route()
}

// OpenEdit opens the task editor prefilled from an existing queue item.
func (e *TaskEditor) OpenEdit(item QueueItem) {
	e.undoAdvice = nil
	e.plan = ""
	e.open = true
	e.manual = false
	e.preset = 0
	e.edit = true
	e.itemID = item.ID
	e.prompt = item.Prompt
	if e.prompt == "" {
		e.prompt = item.Title
	}
	e.taskType = indexOfOrZero(taskTypes, item.TaskKey)
	if item.Model != "" && models[indexOfOrZero(models, item.Model)] != item.Model {
		models = append(models, item.Model)
	}
	e.model = indexOfOrZero(models, item.Model)
	e.provider = indexOfOrZero(providers, item.Provider)
	e.skill = item.Skill
	e.field = 0
}

// Close closes the editor without submitting.
func (e *TaskEditor) Close() {
	e.undoAdvice = nil
	e.open = false
	e.edit = false
	e.itemID = ""
}

// HandleKey processes key events when the editor is open.
func (e *TaskEditor) HandleKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	before := e.choice()
	defer func() {
		if e.preset != 0 && !strings.HasPrefix(e.prompt, templatePrefix(e.preset)) {
			e.preset = 0
		}
		e.route()
		if before != e.choice() || msg.Code == tea.KeyF3 {
			e.undoAdvice = nil
		}
	}()
	if msg.Code == tea.KeyF2 && !e.edit {
		e.template()
		return nil, true
	}
	if msg.Code == tea.KeyF3 && !e.edit {
		e.manual = false
		return nil, true
	}
	if (msg.Code == tea.KeyLeft || msg.Code == tea.KeyRight) && e.field == fieldProvider {
		e.manual = true
	}
	switch {
	case msg.Code == tea.KeyEsc:
		e.Close()
		return nil, true
	case isShiftTab(msg):
		e.field = (e.field - 1 + fieldCount) % fieldCount
		return nil, true
	case msg.Code == tea.KeyTab:
		e.field = (e.field + 1) % fieldCount
		return nil, true
	case msg.Code == tea.KeyLeft:
		e.cyclePrev()
		return nil, true
	case msg.Code == tea.KeyRight:
		e.cycleNext()
		return nil, true
	case msg.Code == tea.KeyBackspace || isCtrlH(msg):
		if e.field == fieldPrompt {
			e.prompt = dropLastRune(e.prompt)
		} else if e.field == fieldSkill {
			e.skill = dropLastRune(e.skill)
		}
		return nil, true
	case msg.Code == tea.KeySpace:
		if e.field == fieldPrompt {
			e.prompt += " "
		} else if e.field == fieldSkill {
			e.skill += " "
		}
		return nil, true
	case msg.Text != "":
		if e.field == fieldPrompt {
			e.prompt += msg.Text
		} else if e.field == fieldSkill {
			e.skill += msg.Text
		}
		return nil, true
	}
	return nil, false
}

func isShiftTab(msg tea.KeyPressMsg) bool {
	key := msg.Key()
	return key.Code == tea.KeyTab && (key.Mod&tea.ModShift) != 0
}

func (e *TaskEditor) cyclePrev() {
	switch e.field {
	case fieldType:
		e.taskType = (e.taskType - 1 + len(taskTypes)) % len(taskTypes)
	case fieldModel:
		e.model = (e.model - 1 + len(models)) % len(models)
	case fieldProvider:
		e.provider = (e.provider - 1 + len(providers)) % len(providers)
		e.resetModel()
	}
}

func (e *TaskEditor) cycleNext() {
	switch e.field {
	case fieldType:
		e.taskType = (e.taskType + 1) % len(taskTypes)
	case fieldModel:
		e.model = (e.model + 1) % len(models)
	case fieldProvider:
		e.provider = (e.provider + 1) % len(providers)
		e.resetModel()
	}
}

// Submit creates the control command for the task.
func (e *TaskEditor) Submit(runtimeDir string, now func() time.Time, client *Client) tea.Cmd {
	prompt := strings.TrimSpace(e.prompt)
	if prompt == "" {
		return nil
	}

	taskKey := taskTypes[e.taskType]

	var cmd loop.ControlCommand
	if e.edit {
		cmd = loop.ControlCommand{
			Action:   "edit-item",
			OrderID:  e.itemID,
			Prompt:   prompt,
			TaskKey:  taskKey,
			Provider: providers[e.provider],
			Model:    models[e.model],
			Skill:    strings.TrimSpace(e.skill),
		}
	} else {
		itemID := fmt.Sprintf("%s-%d", taskKey, now().UnixMilli())
		cmd = loop.ControlCommand{
			Action:   "enqueue",
			OrderID:  itemID,
			Prompt:   prompt,
			TaskKey:  taskKey,
			Provider: providers[e.provider],
			Model:    models[e.model],
			Skill:    strings.TrimSpace(e.skill),
		}
	}

	e.Close()
	return sendControlCmd(runtimeDir, now, client, cmd)
}

func indexOfOrZero(slice []string, value string) int {
	for i, v := range slice {
		if v == value {
			return i
		}
	}
	return 0
}

// Render renders the task editor overlay.
func (e *TaskEditor) Render(width int) string {
	t := components.DefaultTheme
	if width < 30 {
		width = 30
	}
	innerWidth := width - 4

	mode := tr("新建任务", "New task")
	if e.edit {
		mode = tr("编辑任务", "Edit task")
	}

	header := lipgloss.NewStyle().
		Foreground(t.Brand).
		Bold(true).
		Render(mode)

	fields := []struct {
		label    string
		value    string
		editable bool
	}{
		{"Prompt", e.prompt, true},
		{"Type", taskTypes[e.taskType], false},
		{"Model", models[e.model], false},
		{"Provider", providers[e.provider], false},
		{"Skill", e.skill, true},
	}

	var rows []string
	for i, f := range fields {
		label := lipgloss.NewStyle().Foreground(t.Dim).Width(10).Render(f.label)
		value := f.value
		if value == "" && f.editable {
			value = "(empty)"
		}
		if !f.editable {
			value = "← " + value + " →"
		}
		if i == e.field {
			value = lipgloss.NewStyle().Foreground(t.Brand).Bold(true).Render(value)
		} else {
			value = lipgloss.NewStyle().Foreground(t.Secondary).Render(value)
		}
		rows = append(rows, label+" "+value)
	}

	body := strings.Join(rows, "\n")
	hint := "Tab next  ←→ select  Enter submit  Esc cancel"
	if innerWidth-2 < lipgloss.Width(hint) {
		hint = "Tab next  ←→ select\nEnter submit  Esc cancel"
	}
	footer := dimStyle.Render(tr("tab: next field · ←→: cycle · enter: submit · esc: cancel", hint))

	card := &components.Card{
		Title:       header,
		Body:        body,
		Footer:      footer,
		BorderColor: t.Brand,
	}

	return card.Render(width)
}

// Configure uses the project's routes instead of the historic TUI defaults.
func Configure(provider, model string) {
	providers = []string{provider}
	for _, p := range []string{"codex", "claude", "agy"} {
		if p != provider {
			providers = append(providers, p)
		}
	}
	models = []string{model, "default"}
}
func (e *TaskEditor) resetModel() {
	e.model = 0
	if e.provider != 0 {
		e.model = indexOfOrZero(models, "default")
	}
}
