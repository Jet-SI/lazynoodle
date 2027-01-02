package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
)

func TestGraphMetricsAndWriteEdges(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := teamTouchFixture(executing)
		run := w.team
		run.Steps = run.Steps[:2]
		a, b := &run.Steps[0], &run.Steps[1]
		a.Files = []string{"tui"}
		b.Files = []string{"tui/model.go"}
		b.After = nil
		run.serializeWrites()
		a.Work.Sent = true
		w.snapshot.Active = []Session{{ID: "worker", Status: "running", ContextWindowUsagePct: .37, DurationSeconds: 16}}
		w.snapshot.Orders = []snapshot.Order{{ID: a.Work.ID, Stages: []snapshot.Stage{{SessionID: "worker"}}}}
		w.rows = w.dependencyRows(run)
		w.pos = 2
		if w.rows[0].metric() != tr("任务 0/2", "Tasks 0/2") || w.rows[1].metric() != "ctx 37%" || w.rows[2].metric() != "" {
			t.Fatal(w.rows[0].metric(), w.rows[1].metric(), w.rows[2].metric())
		}
		for _, width := range []int{28, 34, 42, 60, 80, 120} {
			w.width = width
			for _, h := range []int{14, 22, 40} {
				lines := w.drawDependencies(width, h)
				for _, line := range lines {
					if ansi.StringWidth(line) > width {
						t.Fatalf("%d x %d %q", width, h, line)
					}
				}
				view := ansi.Strip(strings.Join(lines, "\n"))
				if !strings.Contains(view, "!") || !strings.Contains(view, tr("等待依赖", "Waiting on")) {
					t.Fatalf("%dx%d\n%s", width, h, view)
				}
			}
		}
		p := w.previewText(52, 16)
		if !strings.Contains(strings.Join(p.body, "\n"), "tui/model.go") {
			t.Fatal(p.body)
		}
		a.Work.Done = true
		a.Review.Sent = true
		w.snapshot.Active = nil
		w.snapshot.Orders = nil
		w.snapshot.History.Records = []record{{ID: "worker", Order: a.Work.ID, State: "done", ReportedTokens: 1200}}
		rows := w.dependencyRows(run)
		if rows[1].metric() != "1.2k tok" || rows[0].graphData.done != 0 || len(rows[3].graphData.conflicts) != 1 || rows[3].graphData.conflicts[0].source != 2 {
			t.Fatal(rows[1].metric(), rows[3].graphData)
		}
		a.Review.Done = true
		a.Verdict.Result = "pass"
		b.Serialized = nil
		rows = w.dependencyRows(run)
		if rows[0].graphData.done != 1 || len(rows[3].graphData.conflicts) != 0 {
			t.Fatal("manual edge mislabeled or count wrong")
		}
	}
}

func TestGraphArchivedFailureDoesNotHideLatestTeam(t *testing.T) {
	w := triageFixture(t)
	w.monitorKey("a")
	w.monitor = nil
	w.lastTeam = revisionGraphTeam()
	w.lastTeam.Phase = finished
	w.snapshot.History.Records = append(w.snapshot.History.Records, record{ID: "new", Order: w.lastTeam.Plan.ID, State: "done"})
	w.rows = w.allItems(1)
	if !w.dependencyGraph() {
		t.Fatal("archived failure hid the team")
	}
	if len(w.snapshot.Orders) != 1 || len(w.snapshot.History.Records) != 2 {
		t.Fatal("changed scheduler data")
	}
	w.triage = nil
	w.rows = w.allItems(1)
	if w.dependencyGraph() {
		t.Fatal("hid unresolved order")
	}
}
