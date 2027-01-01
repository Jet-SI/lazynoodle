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
		for _, v2 := range []bool{false, true} {
			d := NewDemo(v2)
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
				review := '4'
				if v2 {
					review = '5'
				}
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
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatal("demo wrote files", entries, err)
	}
}
