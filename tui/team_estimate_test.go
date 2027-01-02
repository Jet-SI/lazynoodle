package tui

import (
	"fmt"
	"strings"
	"testing"
)

func TestTeamEstimates(t *testing.T) {
	var s Snapshot
	for i := 1; i <= 25; i++ {
		r := record{ID: fmt.Sprint(i), Agent: "codex", State: "completed", Step: "build", Seconds: int64(i), ReportedTokens: int64(i * 1000), ReportedUSD: float64(i)}
		if i > 3 {
			r.ReportedUSD = 0
		}
		if i > 4 {
			r.ReportedTokens = 0
		}
		s.History.Records = append(s.History.Records, r)
	}
	fake := s.History.Records[0]
	fake.ID = "failed"
	fake.State = "failed"
	s.History.Records = append([]record{fake, s.History.Records[0]}, s.History.Records...)
	m := s.estimate("codex", "build", "default")
	if m.sessions != 20 || !strings.Contains(m.label(), "2.5k (4/20)") || !strings.Contains(m.label(), "2.0000 (3/20)") || estimateMedian(m.seconds) != 10 {
		t.Fatal(m.label())
	}
	s.Active = []Session{{ID: "1"}}
	m = s.estimate("codex", "build", "default")
	if !strings.Contains(m.label(), "USD — (2/20)") || s.estimate("agy", "build", "").sessions != 0 || s.estimate("codex", "ui", "").sessions != 0 || s.estimate("codex", "build", "custom").sessions != 0 {
		t.Fatal(m.label())
	}
	id := newTeam("goal").Plan.ID
	if estimateRole(record{Order: id + "-1-check", Step: "execute", Title: "some work"}) != "review" || estimateRole(record{Order: id}) != "plan" {
		t.Fatal("misclassified managed session")
	}
	w := teamTouchFixture(preview)
	w.snapshot.History = s.History
	if !strings.Contains(strings.Join(w.teamLines(), " "), "2.5k") {
		t.Fatal("estimate missing from preview")
	}
}
