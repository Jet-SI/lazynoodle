package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestMonitorResizeNavigation(t *testing.T) {
	old := english
	defer SetEnglish(old)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := NewWorkspace(Options{})
		w.snapshot = failedFixture()
		w.available = map[string]bool{"codex": true, "claude": true, "agy": true}
		w.snapshot.History.Records = []record{{ID: "old", Order: "old", Agent: "claude", State: "failed", Body: strings.Repeat("报告 detail ", 45)}}
		key := func(code rune, text string) {
			t.Helper()
			v, cmd := w.Update(tea.KeyPressMsg{Code: code, Text: text})
			if cmd != nil {
				t.Fatal("unexpected dispatch")
			}
			w = v.(Workspace)
			for _, size := range [][2]int{{100, 32}, {34, 10}, {45, 14}, {100, 32}} {
				w.width, w.height = size[0], size[1]
				lines := strings.Split(w.screen(), "\n")
				if len(lines) != w.height {
					t.Fatal(size, "height")
				}
				for _, line := range lines {
					if ansi.StringWidth(line) != w.width {
						t.Fatal(size, "width", line)
					}
				}
			}
		}
		key(tea.KeyF8, "")
		key(tea.KeyEnter, "")
		if w.monitor == nil || w.monitor.confirm == nil {
			t.Fatal("confirmation missing")
		}
		key(tea.KeyEsc, "")
		if w.monitor == nil || w.monitor.confirm != nil {
			t.Fatal("Esc closed monitor")
		}
		key('h', "h")
		key(tea.KeyEnter, "")
		if w.monitor.detail == nil {
			t.Fatal("missing detail")
		}
		key(tea.KeyEsc, "")
		if !w.monitor.history || w.monitor.detail != nil {
			t.Fatal("expected list")
		}
		key(tea.KeyEsc, "")
		if w.monitor == nil || w.monitor.history {
			t.Fatal("expected monitor")
		}
		key(tea.KeyEsc, "")
		if w.monitor != nil {
			t.Fatal("expected dashboard")
		}
	}
}
