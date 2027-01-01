package tui

import "testing"

func TestPlanMovePreservesEdgesAndCancel(t *testing.T) {
	w := Workspace{team: &teamRun{Phase: preview, Plan: job{ID: "plan"}, Steps: []teamStep{
		{proposal: proposal{Prompt: "a"}, WorkModel: "A"},
		{proposal: proposal{Prompt: "b"}},
		{proposal: proposal{Prompt: "c", After: []int{1}}, Serialized: []int{1}},
	}}}
	w.startEditing()
	w.editAssignment("J", "J")
	steps := w.editor.draft.Steps
	if steps[1].WorkModel != "A" || steps[1].Work.ID != "plan-2" || steps[1].Review.ID != "plan-2-check" || steps[2].After[0] != 2 || steps[2].Serialized[0] != 2 {
		t.Fatal(steps)
	}
	w.editAssignment("J", "J")
	if w.editor.pos != 1 || w.editor.notice == "" {
		t.Fatal("crossed dependency")
	}
	w.editAssignment("esc", "")
	if w.team.Steps[2].After[0] != 1 || w.team.Steps[0].Prompt != "a" {
		t.Fatal("leaked edit")
	}
}
