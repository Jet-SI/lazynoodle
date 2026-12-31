package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTaskDialogShowsActiveProvider(t *testing.T) {
	old, en := providers, english
	defer func() { providers, english = old, en }()
	providers = []string{"codex", "claude", "agy"}
	for _, lang := range []bool{true, false} {
		SetEnglish(lang)
		for _, width := range []int{34, 80, 110} {
			w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
			w.width, w.height = width, 24
			w.taskEditor.OpenNew()
			press := func(k rune) { w.taskEditor.HandleKey(tea.KeyPressMsg{Code: k}) }
			for i := 0; i < fieldProvider; i++ {
				press(tea.KeyTab)
			}
			for _, name := range []string{"codex", "claude", "agy", "codex"} {
				view := ansi.Strip(w.taskScreen())
				if !strings.Contains(view, tr("新建任务 · 执行者 ", "New task · ")+name) {
					t.Errorf("en=%v width=%d expected provider %s in title", lang, width, name)
				}
				press(tea.KeyRight)
			}
		}
	}
}
