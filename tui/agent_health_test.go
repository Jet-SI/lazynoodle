package tui

import (
	"fmt"
	"slices"
	"testing"
)

func TestAgentHealthTerminalEvidence(t *testing.T) {
	h := archive{
		events: eventIndex{terminal: map[string]terminalEvent{
			"retry":   {session: "new", failed: true},
			"ok":      {session: "success"},
			"reject":  {session: "user", failed: true, rejected: true},
			"missing": {},
		}},
		Records: []record{
			{Agent: "codex", ID: "new", Order: "retry", State: "completed"},
			{Agent: "codex", ID: "old", Order: "retry", State: "exited"},
			{Agent: "codex", ID: "success", Order: "ok", State: "failed"},
			{Agent: "codex", ID: "user", Order: "reject", State: "failed"},
			{Agent: "codex", ID: "previous", Order: "reject", State: "completed"},
			{Agent: "codex", ID: "archived", Decision: "rejected", State: "failed"},
			{Agent: "codex", ID: "empty", Order: "missing", State: "failed"},
		},
	}
	// Check each session separately so reversed outcomes cannot cancel out.
	success := healthStats{Score: 100, Success: 1}
	failed := healthStats{Score: 0, Failed: 1}
	unknown := healthStats{Score: -1, Unknown: 1}
	want := map[string]healthStats{
		"new": failed, "old": unknown, "success": success, "user": unknown,
		"previous": success, "archived": unknown, "empty": failed,
	}
	for _, r := range h.Records {
		single := archive{events: h.events, Records: []record{r}}
		if got := agentHealth(single, "codex"); got != want[r.ID] {
			t.Errorf("%s: got %+v, want %+v", r.ID, got, want[r.ID])
		}
	}
}

func TestAgentHealthUnknownAndStalled(t *testing.T) {
	h := archive{Records: []record{
		{Agent: "agy", ID: "a", State: "exited", Seconds: 86400},
		{Agent: "agy", ID: "b", State: "stuck", Seconds: 2},
		{Agent: "agy", ID: "c", State: "cancelled"},
		{Agent: "agy", ID: "d", State: "unknown", Seconds: -1},
	}}
	want := healthStats{Score: -1, Unknown: 4, Stalled: 1, MedianSeconds: 43201}
	if got := agentHealth(h, "agy"); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := agentHealth(h, "other"); got != (healthStats{Score: -1}) {
		t.Fatalf("unexpected empty stats %+v", got)
	}
}

func TestAgentHealthRecentUniqueSessions(t *testing.T) {
	h := archive{Records: []record{
		{Agent: "other", ID: "other", State: "failed"},
		{Agent: "codex", ID: "first", State: "done", Seconds: 50},
		{Agent: "codex", ID: "first", State: "failed", Seconds: 1},
		{Agent: "codex", ID: "second", State: "failed", Seconds: 20},
		{Agent: "codex", ID: "third", State: "failed", Seconds: 10},
		{Agent: "codex", ID: "fourth", State: "completed"},
		{Agent: "codex", ID: "fifth", State: "done"},
	}}
	for i := 0; i < 15; i++ {
		h.Records = append(h.Records, record{Agent: "codex", ID: fmt.Sprint(i), State: "exited"})
	}
	h.Records = append(h.Records, record{Agent: "codex", ID: "old", State: "stuck", Seconds: 500})
	before := slices.Clone(h.Records)
	want := healthStats{Score: 60, Success: 3, Failed: 2, Unknown: 15, MedianSeconds: 20}
	if got := agentHealth(h, "Codex"); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !slices.Equal(before, h.Records) {
		t.Fatal("archive records changed")
	}
}
