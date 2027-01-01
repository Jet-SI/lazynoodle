package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestPhoneTaskTouch(t *testing.T) {
	old := english
	defer SetEnglish(old)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, size := range [][2]int{{34, 10}, {45, 39}, {67, 22}} {
			w := phoneFixture(t)
			w.width, w.height = size[0], size[1]
			w.snapshot.Mode = "supervised"
			w.snapshot.LoopState = "idle"
			w.taskEditor.OpenNew()
			press12(&w, "目标6")
			tap := func(x, y int) {
				t.Helper()
				model, cmd := w.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
				if cmd != nil {
					t.Fatal("unexpected command")
				}
				w = model.(Workspace)
				checkTerminalSize(t, w)
			}
			layout := w.taskLayout()
			tap(7, (w.height-layout.height-3)/2+layout.slots+5)
			if w.taskEditor.field != fieldProvider {
				t.Fatal("agent field")
			}
			previous := w.taskEditor.provider
			tap(w.width*5/12, w.height-1)
			if w.taskEditor.provider == previous || !w.taskEditor.manual {
				t.Fatal("select agent")
			}
			tap(w.width*9/12, w.height-1)
			if !w.teamOpen || w.team.Phase != proposed || w.team.Goal != "目标6" {
				t.Fatal("preview")
			}
			if !strings.Contains(ansi.Strip(w.screen()), "Enter") {
				t.Fatal("missing confirmation hint")
			}
			tap(w.width-1, w.height-1)
			if w.teamOpen || !w.taskEditor.open || w.taskEditor.prompt != "目标6" {
				t.Fatal("lost draft")
			}
			tap(w.width-1, w.height-1)
			if w.taskEditor.open || w.draft == nil {
				t.Fatal("close")
			}
		}
	}
}
func TestPhoneQueueKeepsOrderTitle(t *testing.T) {
	w := phoneFixture(t)
	w.snapshot.Queue = []QueueItem{{Provider: "agy", TaskKey: "execute", Prompt: "original prompt"}}
	w.rebuild()
	s := ansi.Strip(w.screen())
	if !strings.Contains(s, "历史问题筛选") || strings.Count(s, "agy · execute") != 1 {
		t.Fatal(s)
	}
}

func TestPhoneTeamReturnAndEdit(t *testing.T) {
	w := phoneFixture(t)
	w.snapshot.Mode = "supervised"
	w.snapshot.LoopState = "idle"
	w.team = newTeam("mobile")
	w.team.Phase = preview
	w.team.Steps = []teamStep{{Work: job{Agent: "codex"}, Review: job{Agent: "claude"}, proposal: proposal{Prompt: "check", Role: "test"}}}
	press12(&w, "6")
	if !w.teamOpen {
		t.Fatal("team shortcut")
	}
	tap := func(code rune) {
		t.Helper()
		buttons := w.teamTouchButtons()
		for i, b := range buttons {
			if b.code != code {
				continue
			}
			next, cmd := w.Update(tea.MouseClickMsg{X: (2*i + 1) * w.width / (2 * len(buttons)), Y: w.height - 1, Button: tea.MouseLeft})
			w = next.(Workspace)
			if cmd != nil || w.team.Phase != preview {
				t.Fatal("unexpected dispatch")
			}
			checkTerminalSize(t, w)
			return
		}
		t.Fatalf("missing button %v", code)
	}
	tap('e')
	if !w.editing() {
		t.Fatal("missing editor")
	}
	tap(tea.KeyRight)
	tap(tea.KeyEsc)
	if w.editing() || !w.teamOpen || w.team.Steps[0].Work.Agent != "codex" {
		t.Fatal("draft not discarded")
	}
	tap(tea.KeyEsc)
	if w.teamOpen {
		t.Fatal("did not return")
	}
}
