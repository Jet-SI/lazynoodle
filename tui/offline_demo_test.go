package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestOfflineDemo(t *testing.T) {
	defer SetEnglish(english)
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		d := NewDemo()
		if d.Init() != nil || d.board.client != nil || len(d.board.studio.docs) > 0 {
			t.Fatal("live demo dependency")
		}
		send := func(msg tea.Msg) {
			t.Helper()
			next, cmd := d.Update(msg)
			if cmd != nil {
				t.Fatal("unexpected command", msg)
			}
			d = next.(Demo)
		}
		for _, sz := range [][2]int{{28, 10}, {45, 39}, {84, 16}, {120, 35}} {
			send(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			for _, key := range "12345nmpxcVRe" {
				send(tea.KeyPressMsg{Code: key, Text: string(key)})
				lines := strings.Split(d.View().Content, "\n")
				if len(lines) != sz[1] || !strings.Contains(ansi.Strip(lines[len(lines)-1]), tr("演示", "Demo")) {
					t.Fatal(sz, key)
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > sz[0] {
						t.Fatal(sz, line)
					}
				}
			}
			review := '5'
			send(tea.KeyPressMsg{Code: review})
			send(tea.KeyPressMsg{Code: 'd'})
			if !strings.Contains(d.View().Content, "README.md") {
				t.Fatal("missing diff")
			}
			send(tea.KeyPressMsg{Code: tea.KeyEsc})
			send(tea.KeyPressMsg{Code: tea.KeyEnter})
			if !d.board.focus || d.board.patch != "" {
				t.Fatal("read report")
			}
			send(tea.KeyPressMsg{Code: tea.KeyLeft})
			if d.board.focus || d.board.confirm != "" || d.board.taskEditor.open {
				t.Fatal("unexpected editor")
			}
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatal("demo wrote files", entries, err)
	}
}

func TestDemoMonitorReadOnly(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, sz := range [][2]int{{28, 10}, {45, 39}, {90, 24}, {120, 35}} {
			d := NewDemo()
			send := func(msg tea.Msg) {
				t.Helper()
				next, cmd := d.Update(msg)
				if cmd != nil {
					t.Fatalf("unexpected command for %v", msg)
				}
				d = next.(Demo)
			}
			send(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			before := d.View().Content
			if len(d.board.snapshot.Active) != 3 || len(d.board.incidents()) != 1 {
				t.Fatal("expected three agents and one alert")
			}
			key := tea.KeyPressMsg{Code: tea.KeyF8}
			if d.board.compactTerminal() {
				key = tea.KeyPressMsg{Code: '8', Text: "8"}
			}
			send(key)
			for _, code := range []rune{'a', 'd', 'h', 'n', 's', tea.KeyEnter, tea.KeyRight} {
				send(tea.KeyPressMsg{Code: code})
			}
			screen := ansi.Strip(d.View().Content)
			if d.board.monitor == nil || d.board.monitor.confirm != nil || !strings.Contains(screen, "codex") || (sz[0] >= 45 && !strings.Contains(screen, "2m 35s")) {
				t.Fatal(sz, screen)
			}
			for _, line := range strings.Split(screen, "\n") {
				if ansi.StringWidth(line) > sz[0] {
					t.Fatal(sz, line)
				}
			}
			send(tea.KeyPressMsg{Code: tea.KeyEsc})
			if d.View().Content != before {
				t.Fatal("monitor changed dashboard")
			}
		}
	}
}
