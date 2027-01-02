package tui

import (
	"lazynoodle/loop"
	"strings"
	"time"
)

// Retry only fresh, acknowledged orders created by this process. Never replay
// history, multi-stage jobs, edits, rejected reviews or ambiguous HTTP failures.
var RetryOnce bool
var Fallback string

type attempts map[string]loop.ControlCommand

func (a attempts) next(s Snapshot, now time.Time) (loop.ControlCommand, bool) {
	for _, r := range s.PendingReviews {
		delete(a, r.OrderID)
	}
	if s.LoopState != "running" && s.LoopState != "idle" {
		return loop.ControlCommand{}, false
	}
	for id, c := range a {
		if now.Sub(c.At) > time.Hour {
			delete(a, id)
			continue
		}
		for _, o := range s.Orders {
			if o.ID != id {
				continue
			}
			if o.Status == "completed" || len(o.Stages) != 1 {
				delete(a, id)
				continue
			}
			st := o.Stages[0]
			if st.Provider != c.Provider || st.Prompt != c.Prompt || st.TaskKey != c.TaskKey || st.Model != c.Model || st.Skill != c.Skill {
				delete(a, id)
				continue
			}
			if o.Status != "failed" || st.Status != "failed" {
				continue
			}
			delete(a, id)
			if s.retryBlocked(id, st.SessionID) {
				continue
			}
			for _, v := range s.ActiveOrderIDs {
				if v == id {
					return loop.ControlCommand{}, false
				}
			}
			if Fallback != "" && Fallback != c.Provider {
				c.OrderID = id + "-retry"
				c.Provider = Fallback
				c.Model = "default"
				return c, true
			}
			return loop.ControlCommand{Action: "requeue", OrderID: id}, true
		}
	}
	return loop.ControlCommand{}, false
}
func (m *Model) track(c loop.ControlCommand) {
	if !RetryOnce || c.Action != "enqueue" || c.OrderID == "" || strings.HasSuffix(c.OrderID, "-retry") {
		return
	}
	if m.attempts == nil {
		m.attempts = attempts{}
	}
	m.attempts[c.OrderID] = c
}
