package tui

import (
	"fmt"
	"slices"
)

// Moving adjacent independent steps preserves the direction of all other edges.
// Keep the job IDs tied to their display numbers for worker and retry validation.
func (e *assignmentEditor) move(delta int) {
	t := &e.draft
	a, b := e.pos, e.pos+delta
	if t.Phase != preview || b < 0 || b >= len(t.Steps) || (delta != 1 && delta != -1) {
		return
	}
	if slices.Contains(t.Steps[max(a, b)].After, min(a, b)+1) {
		e.notice = tr("不能越过前置任务", "Blocked by prerequisite")
		return
	}
	t.Steps[a], t.Steps[b] = t.Steps[b], t.Steps[a]
	for i := range t.Steps {
		x := &t.Steps[i]
		for _, edges := range [][]int{x.After, x.Serialized} {
			for n, dep := range edges {
				switch dep {
				case a + 1:
					edges[n] = b + 1
				case b + 1:
					edges[n] = a + 1
				}
			}
			slices.Sort(edges)
		}
		x.Work.ID = fmt.Sprintf("%s-%d", t.Plan.ID, i+1)
		x.Review.ID = x.Work.ID + "-check"
	}
	e.pos = b
}
