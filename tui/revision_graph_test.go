package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

func revisionGraphTeam() *teamRun {
	return &teamRun{Phase: executing, Plan: job{ID: "plan"}, Steps: []teamStep{
		{
			proposal: proposal{Prompt: strings.Repeat("接口 API ", 12)},
			Rounds: []previousRound{
				{job{ID: "a"}, job{ID: "check-a"}, verdict{"aaa1111", "changes", "fix API"}},
				{job{ID: "b"}, job{ID: "check-b"}, verdict{"bbb2222", "changes", "add tests"}},
			},
			Work: job{ID: "c"}, Review: job{ID: "check-c", Sent: true},
			Head: "ccc3333", Verdict: verdict{"ccc3333", "pass", "tests OK"},
		},
		{proposal: proposal{After: []int{1}}, Work: job{ID: "next"}},
	}}
}

func TestRevisionGraphChain(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := Workspace{team: revisionGraphTeam()}
		w.snapshot.History.Records = []record{{ID: "session", Order: "check-b", Body: "original report", Action: "original action"}}
		w.rows = w.items(1)
		ids := []string{"plan", "a", "check-a", "b", "check-b", "c", "check-c", "next"}
		if len(w.rows) != len(ids) {
			t.Fatal(w.rows)
		}
		for i, id := range ids {
			r := w.rows[i]
			if r.key != "dep:"+id || (i > 0 && !slices.Equal(r.deps, []int{i - 1})) {
				t.Fatal(i, r)
			}
			if i == 0 || i == 7 {
				continue
			}
			w.pos = i
			round := (i - 1) / 2
			head := []string{"aaa1111", "bbb2222", "ccc3333"}[round]
			summary := []string{"fix API", "add tests", "tests OK"}[round]
			lines := w.drawDependencies(26, 12)
			view := ansi.Strip(strings.Join(lines, "\n"))
			if len(lines) > 12 || !strings.Contains(view, head) || !strings.Contains(view, summary) {
				t.Fatal(id, view)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > 26 {
					t.Fatal(line)
				}
			}
		}
		if !strings.Contains(w.rows[5].Title, tr("返工 2", "Revision 2")) || !strings.Contains(w.rows[6].Title, tr("审查通过", "Passed")) {
			t.Fatal(w.rows)
		}
		if r := w.rows[4]; r.Body != "original report" || !strings.Contains(r.Action, "original action") || r.State != "failed" {
			t.Fatal(r)
		}
		w.pos = 4
		if view := strings.Join(w.drawDependencies(60, 38), "\n"); !strings.Contains(view, "original report") {
			t.Fatal(view)
		}
		w.team.Steps[0].Review.Sent = false
		w.team.Steps[0].Verdict = verdict{}
		rows := w.items(1)
		if !slices.Equal(rows[6].deps, []int{5}) || !strings.Contains(rows[5].Action, "ccc3333") || strings.Contains(rows[5].Action, "add tests") {
			t.Fatal(rows)
		}
	}
}

func TestRevisionGraphPendingOldDrafts(t *testing.T) {
	w := Workspace{lastTeam: revisionGraphTeam()}
	w.lastTeam.Phase = finished
	w.lastTeam.Superseded = []string{"plan-other"}
	w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: "a"}, {OrderID: "b"}}
	w.snapshot.Orders = []snapshot.Order{{ID: "a"}}
	w.rows = w.items(1)
	if !w.dependencyGraph() || w.rows[1].review != 0 || w.rows[3].review != 1 {
		t.Fatal(w.rows)
	}
	w.snapshot.Orders = append(w.snapshot.Orders, snapshot.Order{ID: "unrelated"})
	if w.currentTeam() != nil {
		t.Fatal("hid unrelated order")
	}
	w.snapshot.Orders = nil
	w.snapshot.Active = []Session{{ID: "running"}}
	if w.currentTeam() != nil {
		t.Fatal("hid active session")
	}
	w.snapshot.Active = nil
	for _, id := range []string{"c", "plan-other", "check-b", ""} {
		w.snapshot.PendingReviews[1].OrderID = id
		if w.currentTeam() != nil {
			t.Fatal("hid pending review", id)
		}
	}
}
