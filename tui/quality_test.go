package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/loop"
)

func TestQualitySampleAttribution(t *testing.T) {
	var s Snapshot
	s.Active = []Session{{ID: "active"}}
	s.PendingReviews = []loop.PendingReviewItem{{SessionID: "pending"}}
	h := &s.History
	h.Records = []record{
		{ID: "success", Agent: "Codex", State: "done", Decision: "merged", Seconds: 20, ReportedTokens: 500},
		{ID: "success", Agent: "codex", State: "failed", ReportedTokens: 300},
		{ID: "failed", Agent: "codex", Order: "retry", State: "failed", Seconds: 10, ReportedTokens: 400},
		{ID: "retry", Agent: "codex", Order: "retry", State: "exited"},
		{ID: "changes", Agent: "codex", Order: "c", State: "failed"},
		{ID: "rejected", Agent: "codex", State: "failed", Decision: "rejected"},
		{ID: "dirty", Agent: "codex", Order: "d", State: "failed"},
		{ID: "blocked", Agent: "codex", State: "done", Body: "write permission denied"},
		{ID: "unknown", Agent: "codex", State: "unknown"},
		{ID: "active", Agent: "codex", State: "done"},
		{ID: "pending", Agent: "codex", State: "done"},
		{ID: "none", Agent: "agy", State: "unknown", Body: "changes requested"},
	}
	h.events.terminal = map[string]terminalEvent{"retry": {session: "retry"}, "c": {session: "changes", failed: true}, "d": {session: "dirty", failed: true}}
	h.events.stages = map[string]stageRef{
		"dirty":   {Order: "d", Session: "dirty", Reason: "merge failed: checkout has changes"},
		"changes": {Order: "c", Session: "changes", Reason: "changes requested: fix tests"},
	}
	got := qualitySamples(s, 20)
	if len(got) != 2 || got[0].name != "agy" || got[0].reported != 0 || got[0].changes != 0 || got[0].median() != "—" {
		t.Fatal(got)
	}
	q := got[1]
	if q.sessions != 8 || q.blocked != 1 || q.passed != 2 || q.failed != 1 || q.unrated != 1 || q.changes != 1 || q.merged != 1 || q.rejected != 1 || q.mergeErrors != 1 || q.tokens != 900 || q.reported != 2 || q.median() != "15s" {
		t.Fatal(q)
	}
	if qualityRate(0, 0) != "—" || qualityRate(1, 3) != "33% (1/3)" {
		t.Fatal("rates")
	}
}

func TestQualityKeysAndSize(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		w := NewDemo().board
		for i := range 25 {
			w.snapshot.History.Records = append(w.snapshot.History.Records, record{ID: string(rune('a' + i)), State: "completed", Agent: "codex"})
		}
		for _, sz := range [][2]int{{28, 10}, {44, 19}, {68, 26}, {120, 38}} {
			w.width, w.height = sz[0], sz[1]
			send := func(msg tea.Msg) { next, _ := w.update(msg); w = next.(Workspace) }
			send(tea.KeyPressMsg{Code: tea.KeyF10})
			send(tea.KeyPressMsg{Code: tea.KeyTab})
			if !w.dev.quality || !strings.Contains(w.screen(), "agy") {
				t.Fatal(w.screen())
			}
			if len(qualitySamples(w.snapshot, 20)) != 2 || qualitySamples(w.snapshot, 20)[1].sessions != 20 {
				t.Fatal("limit")
			}
			before := w.dev.allQuality
			send(tea.KeyPressMsg{Code: 'r', Text: "r"})
			if before == w.dev.allQuality || qualitySamples(w.snapshot, 0)[1].sessions != 25 {
				t.Fatal("range")
			}
			send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
			if w.height == 10 && w.dev.qualityOffset == 0 {
				t.Fatal("wheel")
			}
			lines := strings.Split(w.screen(), "\n")
			if len(lines) != w.height {
				t.Fatal(len(lines))
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > w.width {
					t.Fatal(sz, l)
				}
			}
			send(tea.KeyPressMsg{Code: tea.KeyEsc})
			if w.dev.trends || w.dev.quality {
				t.Fatal("did not close")
			}
		}
	}
}
