package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/loop"
)

func TestReadingShortcuts(t *testing.T) {
	for _, studio := range []bool{false, true} {
		for _, width := range []int{45, 120} {
			for _, key := range []rune{tea.KeyRight, tea.KeyEnter} {
				for _, page := range []int{0, 1, 2, 3, 4} {
					w := phoneFixture(t)
					w.width = width
					w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: "check", Title: "pending", WorktreePath: "tree"}}
					w.snapshot.Trees = []gitTree{{Name: "work", Path: "tree"}}
					r := w.snapshot.History.Records[0]
					r.ID = "second"
					w.snapshot.History.Records = append(w.snapshot.History.Records, r)
					if studio {
						w.EnableStudio()
					}
					if page == 1 {
						w.tabs[1] = 2
					}
					w.switchTo(page)
					if len(w.rows) == 0 || page == 3 && w.rows[0].group == "" {
						t.Fatalf("missing fixture page %d", page)
					}
					before := w.rows[w.pos].key
					model, cmd := w.Update(tea.KeyPressMsg{Code: key})
					w = model.(Workspace)
					if cmd != nil || !w.focus || w.patch != "" || w.confirm != "" || w.rows[w.pos].key != before || len(w.expanded) != 0 {
						t.Fatalf("read page=%d width=%d studio=%v key=%d", page, width, studio, key)
					}
					checkTerminalSize(t, w)
					back := tea.KeyLeft
					if key == tea.KeyEnter {
						back = tea.KeyEsc
					}
					model, _ = w.Update(tea.KeyPressMsg{Code: back})
					w = model.(Workspace)
					if w.focus || w.rows[w.pos].key != before {
						t.Fatal("back", page)
					}
					if page == 2 || page == 1 {
						model, cmd = w.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
						if cmd == nil || model.(Workspace).patch == "" {
							t.Fatal("diff", page)
						}
					}
					if page == 3 {
						press12(&w, " ")
						if !w.expanded[r.Order] {
							t.Fatal("space should expand")
						}
					}
				}
			}
		}
	}
}

func TestWorkflowReadAndBack(t *testing.T) {
	for _, width := range []int{45, 120} {
		for _, key := range []rune{tea.KeyRight, tea.KeyEnter} {
			w := phoneFixture(t)
			w.width = width
			if width >= 68 {
				w.choose(2)
			}
			next, _ := w.Update(tea.KeyPressMsg{Code: key})
			w = next.(Workspace)
			if !w.focus || w.pos != 2 || !strings.Contains(ansi.Strip(w.screen()), "missing dependency") {
				t.Fatalf("report %d %d", width, key)
			}
			next, _ = w.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
			w = next.(Workspace)
			if !w.graphOpen() || w.pos != 2 {
				t.Fatal("back to graph")
			}
		}
	}
}

func TestAlertArrowsOnlyPreview(t *testing.T) {
	w := phoneFixture(t)
	w.available = map[string]bool{"codex": true, "claude": true}
	w.snapshot.History.Records = append(w.snapshot.History.Records, record{ID: "old", Order: "past", State: "failed", Body: "past issue"})
	press12(&w, "8")
	arrow := func(key rune) {
		t.Helper()
		next, cmd := w.Update(tea.KeyPressMsg{Code: key})
		if cmd != nil {
			t.Fatal("unexpected dispatch")
		}
		w = next.(Workspace)
	}
	arrow(tea.KeyRight)
	if w.monitor == nil || w.monitor.confirm == nil {
		t.Fatal("preview")
	}
	arrow(tea.KeyLeft)
	if w.monitor == nil || w.monitor.confirm != nil {
		t.Fatal("cancel preview")
	}
	press12(&w, "h")
	arrow(tea.KeyRight)
	if w.monitor.detail == nil || w.monitor.detail.ID != "old" {
		t.Fatal("history report")
	}
	arrow(tea.KeyLeft)
	if w.monitor.detail != nil || !w.monitor.history {
		t.Fatal("history list")
	}
	arrow(tea.KeyLeft)
	if w.monitor == nil || w.monitor.history {
		t.Fatal("alerts")
	}
	arrow(tea.KeyLeft)
	if w.monitor != nil {
		t.Fatal("dashboard")
	}
}
