package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestSingleSuggestion(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		w := teamTouchFixture(proposed)
		goal := tr("修正 README.md 中的错别字", "Fix a typo in README.md")
		w.team = newTeam(goal)
		w.available = map[string]bool{"codex": false, "claude": true, "agy": true}
		w.taskEditor = TaskEditor{open: true, plan: "team", prompt: goal}
		if !w.singleSuggested() || !strings.Contains(w.team.planPrompt(), decompositionGuide) {
			t.Fatal(goal)
		}
		for _, width := range []int{28, 34, 42, 60} {
			w.width = width
			buttons := w.teamTouchButtons()
			if len(buttons) < 2 || buttons[len(buttons)-2].code != 's' {
				t.Fatal("missing Solo button", buttons)
			}
			view := w
			view.teamTouch(tea.MouseClickMsg{X: ((len(buttons)-2)*width + len(buttons) - 1) / len(buttons), Y: w.height - 1, Button: tea.MouseLeft})
			if view.team != nil || view.teamOpen || !view.taskEditor.open || view.taskEditor.prompt != goal || w.team.Plan.Sent {
				t.Fatalf("Solo touch at %d did not return to draft", width)
			}
			if ansi.StringWidth(w.teamTouchFooter()) != width {
				t.Fatal(w.teamTouchFooter())
			}
		}
		if w.teamKey(tea.KeyPressMsg{Code: 's', Text: "s"}) != nil || w.team != nil || w.teamOpen || !w.taskEditor.open || w.taskEditor.prompt != goal || w.taskEditor.plan != "" {
			t.Fatal("unexpected submission or lost draft")
		}
	}
}

func TestKeepTeamIntent(t *testing.T) {
	w := teamTouchFixture(proposed)
	for _, goal := range []string{"重构服务", "分工修改文案", "修正 README.md 和 guide.md 的错别字", "Fix typo then review", "Rename across multiple files", "团队只改文案"} {
		w.team = newTeam(goal)
		w.taskEditor = TaskEditor{open: true, plan: "team", prompt: goal}
		if w.singleSuggested() {
			t.Fatal(goal)
		}
	}
	for _, change := range []func(*teamRun){
		func(r *teamRun) { r.undoPlanner = "codex" },
		func(r *teamRun) { r.ShareSummaries = true },
		func(r *teamRun) { r.Template = 2 },
		func(r *teamRun) { r.BudgetUSD = 5 },
		func(r *teamRun) { r.Rework = true },
		func(r *teamRun) { r.Phase = planning },
	} {
		w.team = newTeam("Fix typo")
		w.taskEditor.prompt = w.team.Goal
		change(w.team)
		w.singleDraft()
		if w.team == nil {
			t.Fatal("lost explicit workflow")
		}
	}
}
