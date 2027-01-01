package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/loop"
)

func TestChecksPanel(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, size := range [][2]int{{28, 10}, {39, 24}, {58, 42}, {102, 32}, {160, 50}} {
			w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
			w.width, w.height = size[0], size[1]
			w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: "one", Title: "第一个工单"}, {OrderID: "two", Title: "第二个工单"}}
			w.rebuild()
			key := func(k rune) tea.Cmd {
				next, cmd := w.Update(tea.KeyPressMsg{Code: k})
				w = next.(Workspace)
				return cmd
			}
			screen := func() {
				t.Helper()
				lines := strings.Split(ansi.Strip(w.screen()), "\n")
				if len(lines) != w.height {
					t.Fatalf("%v height %d", size, len(lines))
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > w.width {
						t.Fatalf("%v overflow %q", size, line)
					}
				}
			}
			key('v')
			if !w.checks.open {
				t.Fatal("not open")
			}
			screen()
			key(tea.KeyDown)
			if w.checks.order != "two" || key('r') != nil {
				t.Fatal("non-head dispatch")
			}
			key(tea.KeyUp)
			for _, k := range []rune{tea.KeyEnter, tea.KeyRight, 'h'} {
				cmd := key(k)
				if cmd == nil || w.checks.mode != "loading" {
					t.Fatalf("read %d: %v", k, w.checks)
				}
				key(tea.KeyEsc)
				w.applyChecks(verificationResult{seq: w.checks.seq - 1, mode: "preview"})
				if w.checks.mode != "" {
					t.Fatal("stale result reopened preview")
				}
			}
			w.checks.mode = "preview"
			w.checks.lines = []string{strings.Repeat("中文 preview ", 220)}
			screen()
			if key('y') != nil || key(tea.KeyEnter) != nil {
				t.Fatal("early confirmation")
			}
			key('G')
			screen()
			key(tea.KeyEsc)
			key(tea.KeyEsc)
			if w.checks.open {
				t.Fatal("esc")
			}
		}
	}
}
