package tui

import (
	"lazynoodle/loop"
	"strconv"
	"testing"
)

func TestHistoricalIssueBoundaries(t *testing.T) {
	s := failedFixture()
	s.Orders = nil
	s.History.events.terminal["ok"] = terminalEvent{session: "ok"}
	s.History.events.terminal["rejected"] = terminalEvent{session: "rejected", failed: true, rejected: true}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: "wait"}}
	s.Active = []Session{{ID: "live"}}
	s.ActiveOrderIDs = []string{"active"}
	for _, id := range []string{"ok", "rejected", "wait", "active", "live", "merged", "deny", "unknown", "stuck"} {
		r := record{ID: id, Order: id, State: "failed"}
		switch id {
		case "merged":
			r.Decision = "merged"
		case "deny":
			r.Decision = "rejected"
		case "unknown":
			r.State = "unknown"
		case "stuck":
			r.State = "stuck"
			r.Body = "write permission denied"
		}
		s.History.Records = append(s.History.Records, r)
	}
	if rows := historicalIssues(s); len(rows) != 0 {
		t.Fatal(rows)
	}
	for i := 0; i < 25; i++ {
		r := record{ID: strconv.Itoa(i), Order: "task", State: "failed"}
		s.History.Records = append(s.History.Records, r, r)
	}
	rows := historicalIssues(s)
	if len(rows) != 20 || rows[19].ID != "19" {
		t.Fatal(rows)
	}
}
