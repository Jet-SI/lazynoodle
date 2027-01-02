package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestDemoNodeSimulation(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		d := NewTeamDemo()
		send := func(keys ...rune) {
			t.Helper()
			for _, k := range keys {
				msg := tea.KeyPressMsg{Code: k}
				if k >= ' ' && k < 127 {
					msg.Text = string(k)
				}
				next, cmd := d.Update(msg)
				if cmd != nil {
					t.Fatal("demo returned command")
				}
				d = next.(Demo)
			}
		}
		send('i', 's', 'q')
		for _, width := range []int{28, 44, 96} {
			d.board.width, d.board.height = width, 10
			view := d.View().Content
			if !strings.Contains(view, tr("演示", "Demo")) {
				t.Fatal(view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > width {
					t.Fatal(line)
				}
			}
		}
		send(tea.KeyEnter)
		if d.board.snapshot.Active[0].IdleSeconds != 0 || !strings.Contains(d.board.snapshot.Active[0].CurrentAction, tr("模拟", "Simulated")) {
			t.Fatal("steer")
		}
		send('i', 'p', tea.KeyEsc)
		if d.board.team.Paused {
			t.Fatal("cancel")
		}
		send('i', 'p', tea.KeyEnter)
		if !d.board.team.Paused {
			t.Fatal("pause")
		}
		send('j', 'j', 'j')
		send('i', 'r', tea.KeyEnter)
		if d.board.team.Steps[3].Work.Agent != "agy" || !d.board.team.Paused {
			t.Fatal("reassign")
		}
		if !strings.Contains(ansi.Strip(d.board.screen()), "agy · "+tr("调度已暂停", "Scheduling paused")) {
			t.Fatal(d.board.screen())
		}
		send('i', 'p', tea.KeyEnter)
		if d.board.team.Paused || d.board.client != nil {
			t.Fatal("resume")
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
}
