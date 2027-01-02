package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"lazynoodle/loop"
)

func TestDeliveryOutcomesAcrossRecoveryAndRouting(t *testing.T) {
	for _, reason := range []string{"merge failed: dirty checkout", "changes requested", "changes requested: add tests", "rejected by user"} {
		t.Run(reason, func(t *testing.T) {
			s := failedFixture()
			const id = "execute-42"
			r := record{Order: id, ID: "s1", Agent: "claude", State: "failed"}
			s.History.Records = []record{r}
			s.History.events.ends = map[string]stageEnd{r.ID: {order: id, failed: true, reason: reason}}
			if _, ok := failedOrder(s, id); ok {
				t.Fatal("offered single-order takeover")
			}
			now := time.Now()
			for _, session := range []string{"s1", ""} {
				s.Orders[0].Stages[0].SessionID = session
				a := attempts{id: {Action: "enqueue", OrderID: id, Provider: r.Agent, Prompt: "do it", TaskKey: "execute", At: now}}
				if _, ok := a.next(s, now); ok || len(a) != 0 {
					t.Fatal("replayed delivery", session)
				}
			}
			if stats := agentHealth(s.History, r.Agent); stats.known() != 0 {
				t.Fatal("execution score", stats)
			}
			if q := qualitySamples(s, 20); len(q) != 1 || q[0].knownResults() != 0 {
				t.Fatal(q)
			}
			w := recoveryFixture(t)
			f := w.team.Failure
			w.snapshot.History.events.stages = map[string]stageRef{f.Session: {Session: f.Session, Order: f.Order, Reason: reason}}
			if w.canRecover() || matchesFailure(w.snapshot, w.team.failedStep(), f.Session) {
				t.Fatal("offered team retry")
			}
		})
	}
}

func TestDeliveryEvidenceIsSessionScoped(t *testing.T) {
	s := failedFixture()
	id := s.Orders[0].ID
	s.History.events.ends = map[string]stageEnd{"previous": {order: id, failed: true, reason: "changes requested"}}
	if _, ok := failedOrder(s, id); !ok {
		t.Fatal("old session blocked a new failure")
	}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: id}}
	if _, ok := failedOrder(s, id); ok {
		t.Fatal("pending review eligible")
	}
}

func TestLegacyDeliveryWithoutSession(t *testing.T) {
	for _, reason := range []string{"merge failed: checkout dirty", "changes requested", "process exited"} {
		dir := t.TempDir()
		data := []byte(`{"type":"stage.failed","payload":{"order_id":"old","stage_index":0,"reason":"` + reason + `"}}`)
		if err := os.WriteFile(filepath.Join(dir, "loop-events.ndjson"), data, 0600); err != nil {
			t.Fatal(err)
		}
		var s Snapshot
		s.History.events = readIndex(dir, eventIndex{})
		if s.retryBlocked("old", "") != (reason != "process exited") {
			t.Fatal(reason)
		}
	}
}
