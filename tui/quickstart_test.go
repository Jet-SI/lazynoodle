package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestQuickStartRoundtrip(t *testing.T) {
	old := english
	defer SetEnglish(old)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, size := range [][2]int{{34, 10}, {45, 14}, {105, 36}} {
			w := NewWorkspace(Options{})
			w.width, w.height = size[0], size[1]
			w.ShowWorkflow()
			before := w.screen()
			if !strings.Contains(before, "F1") {
				t.Fatal("missing empty-state hint", ansi.Strip(before))
			}
			key := func(code rune, mods ...tea.KeyMod) {
				var mod tea.KeyMod
				if len(mods) > 0 {
					mod = mods[0]
				}
				m, cmd := w.Update(tea.KeyPressMsg{Code: code, Mod: mod})
				if cmd != nil {
					t.Fatal("guide should not dispatch")
				}
				w = m.(Workspace)
				lines := strings.Split(w.screen(), "\n")
				if len(lines) != w.height {
					t.Fatal("height", size)
				}
				for _, line := range lines {
					if ansi.StringWidth(line) != w.width {
						t.Fatalf("width %v: %q", size, line)
					}
				}
			}
			key(tea.KeyF1)
			if !w.help || !w.quickStart {
				t.Fatal("guide not open")
			}
			key(tea.KeyPgDown)
			key(tea.KeyTab)
			if !w.help || w.quickStart || w.helpScroll != 0 {
				t.Fatal("shortcut view")
			}
			key(tea.KeyTab, tea.ModShift)
			if !w.quickStart {
				t.Fatal("back to guide")
			}
			key(tea.KeyEsc)
			if w.screen() != before {
				t.Fatal("dashboard changed")
			}
		}
	}
}

func TestConfirmationScrollBounds(t *testing.T) {
	w := NewWorkspace(Options{})
	w.width, w.height = 40, 12
	w.monitor = &monitor{confirm: &incident{prompt: strings.Repeat("line\n", 24)}}
	end := w.confirmLimit()
	if end == 0 {
		t.Fatal("test needs overflow")
	}
	w.monitor.offset = end
	w.monitorKey("j")
	w.monitorKey("k")
	if w.monitor.offset != end-1 {
		t.Fatal("scroll stuck at bottom")
	}
	w.height = 22
	w.monitorKey("up")
	if w.monitor.offset != w.confirmLimit()-1 {
		t.Fatal("scroll stuck after resize")
	}
}
