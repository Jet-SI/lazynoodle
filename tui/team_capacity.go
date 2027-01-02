package tui

import (
	"fmt"
	"strings"
)

// A submission occupies a slot before it first appears in Active. Work
// awaiting human review, on the other hand, must release its slot for the
// independent reviewer. Never infer completion from this accounting.
type teamCapacity struct {
	limit, used int
	load        map[string]int
}

func (t *teamRun) capacity(s Snapshot) teamCapacity {
	c := teamCapacity{limit: s.MaxConcurrency, load: map[string]int{}}
	orderOf := map[string]string{}
	for _, o := range s.Orders {
		for _, st := range o.Stages {
			if st.SessionID != "" {
				orderOf[st.SessionID] = o.ID
			}
		}
	}
	occupied := map[string]bool{}
	for _, p := range s.PendingReviews {
		occupied[p.OrderID] = true
	}
	for _, a := range s.Active {
		c.used++
		c.load[normalizeProvider(a.Provider)]++
		order := orderOf[a.ID]
		if order == "" {
			order = s.History.events.stages[a.ID].Order
		}
		if order != "" {
			occupied[order] = true
		}
		if a.WorktreeName != "" {
			occupied[a.WorktreeName] = true
		}
	}
	for _, x := range t.Steps {
		for _, j := range []job{x.Work, x.Review} {
			if !j.Sent || j.Done || j.ID == "" || occupied[j.ID] {
				continue
			}
			if _, ok := s.History.events.terminal[j.ID]; ok {
				continue
			}
			// Native Noodle names its first stage <order>-0-execute.
			active := false
			for _, a := range s.Active {
				if a.ID == j.ID || a.WorktreeName == j.ID+"-0-execute" || strings.HasPrefix(a.ID, j.ID+"-0-execute-") {
					active = true
					break
				}
			}
			if !active {
				c.used++
				c.load[normalizeProvider(j.Agent)]++
			}
		}
	}
	return c
}
func (c teamCapacity) full() bool { return c.limit > 0 && c.used >= c.limit }
func (c teamCapacity) label() string {
	return fmt.Sprintf(tr("并发占用 %d/%d · 含派发中", "Capacity %d/%d · incl. submitted"), c.used, c.limit)
}

// Local CLI availability is a preference. An attached scheduler may have a
// different PATH. Never silently replace an approved agent or model.
func (c teamCapacity) prefer(a, b *job, available map[string]bool) bool {
	if b == nil {
		return true
	}
	av, ak := available[a.Agent]
	bv, bk := available[b.Agent]
	if ak && bk && av != bv {
		return av
	}
	return c.load[normalizeProvider(a.Agent)] < c.load[normalizeProvider(b.Agent)]
}
