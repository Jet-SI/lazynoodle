package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestDeveloperInputIsolation(t *testing.T) {
	w := NewDemo(true).board
	w.width, w.height = 44, 16
	send := func(m tea.Msg) { next, _ := w.update(m); w = next.(Workspace) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	key(tea.KeyF10)
	key('n')
	if !strings.Contains(w.screen(), "Tokens") || w.taskEditor.open || w.studio.menu != "" {
		t.Fatal(w.screen())
	}
	key(tea.KeyEsc)
	w.focus = true
	w.patch = "diff --git a/x b/x\n@@ -1 +1 @@\n-original\n+change"
	key('/')
	send(tea.PasteMsg{Content: "chan\nge"})
	key(tea.KeyEnter)
	if w.dev.query != "change" || !strings.Contains(w.screen(), "+change") {
		t.Fatal(w.screen())
	}
	key(tea.KeyEsc)
	if w.patch == "" || w.dev.query != "" {
		t.Fatal("clear filter before closing")
	}
	key(tea.KeyEsc)
	if w.patch != "" || w.dev.index != nil {
		t.Fatal("patch not closed")
	}
}
