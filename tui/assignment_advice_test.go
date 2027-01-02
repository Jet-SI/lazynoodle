package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func adviceBoard(t *testing.T) Workspace {
	t.Helper()
	old := providers
	t.Cleanup(func() { providers = old })
	providers = []string{"codex", "claude", "agy"}
	w := NewWorkspace(Options{})
	w.available = map[string]bool{"codex": true, "claude": true, "agy": true}
	w.taskEditor = TaskEditor{open: true, prompt: "Fix the UI layout", manual: true}
	return w
}

func TestAdviceByTask(t *testing.T) {
	w := adviceBoard(t)
	for i := range 5 {
		state := "done"
		if i == 0 {
			state = "failed"
		}
		w.snapshot.History.Records = append(w.snapshot.History.Records,
			record{ID: fmt.Sprint("a", i), Title: "改进界面交互并测试：弹窗", Agent: "codex", State: state},
			record{ID: fmt.Sprint("b", i), Title: "Fix UI layout", Agent: "claude", State: "done"})
		a := w.taskAdvice()
		if i < 4 && a.alternative != "" {
			t.Fatal("small sample", a)
		}
	}
	a := w.taskAdvice()
	if a.alternative != "claude" || !strings.Contains(a.reason, "4/5→5/5") || w.taskEditor.provider != 0 {
		t.Fatal(a)
	}
	w.taskEditor.prompt = "Add regression tests"
	if a := w.taskAdvice(); a.alternative != "" {
		t.Fatal("unrelated history", a)
	}
	w.taskEditor.prompt = "Fix UI layout"
	w.snapshot.Active = []Session{{Provider: "claude"}}
	if a := w.taskAdvice(); a.alternative != "" {
		t.Fatal("busy replacement", a)
	}
	w.snapshot.Active = nil
	w.applyAdvice()
	if w.taskEditor.provider != 1 || !w.taskEditor.manual || !w.taskEditor.open {
		t.Fatal(w.taskEditor)
	}
}

func TestAdviceWaveLoad(t *testing.T) {
	w := adviceBoard(t)
	w.team = newTeam("Wave")
	w.team.acceptPlan(examplePlan)
	for i := range w.team.Steps {
		w.team.Steps[i].Work.Agent = "codex"
		w.team.Steps[i].Review.Agent = "claude"
	}
	a := w.planAdvice()
	if a[0].worker.alternative != "" || a[1].worker.alternative != "agy" || a[2].worker.alternative != "" {
		t.Fatal(a)
	}
	w.team.Steps[1].WorkModel = "custom"
	if w.planAdvice()[1].worker.alternative != "" {
		t.Fatal("custom model changed")
	}
	w.team.Steps[1].WorkModel = ""
	w.acceptAdvice()
	if w.team.Steps[1].Work.Agent != "agy" || w.team.Steps[1].Review.Agent != "claude" || w.team.Phase != preview {
		t.Fatal("preview diverged")
	}
	for _, a := range w.planAdvice() {
		if a.worker.alternative != "" {
			t.Fatal("unstable", a)
		}
	}
}

func TestAdviceManagedAndTouch(t *testing.T) {
	w := adviceBoard(t)
	w.snapshot.Active = []Session{{Provider: "codex"}}
	w.available["claude"] = false
	w.client = &Client{review: managedReview}
	if a := w.taskAdvice(); a.alternative != "" {
		t.Fatal(a)
	}
	w.client = nil
	w.width, w.height = 40, 20
	layout := w.taskLayout()
	key := w.taskTouchKey(tea.Mouse{X: 4, Y: (w.height-1-layout.height-2)/2 + 1, Button: tea.MouseLeft})
	if key != tea.KeyF7 {
		t.Fatal(key)
	}
	next, cmd := w.update(tea.KeyPressMsg{Code: key})
	w = next.(Workspace)
	if cmd != nil || !w.taskEditor.open || providers[w.taskEditor.provider] != "agy" {
		t.Fatal("tap submitted or lost prompt")
	}
}

func TestAdviceThreshold(t *testing.T) {
	// 5/6 vs 7/11 differs by 19.7 points even though the truncated rates are 83 and 63.
	if scoreGap(qualitySample{passed: 5, failed: 1}, qualitySample{passed: 7, failed: 4}) >= 20 {
		t.Fatal("rounded up a marginal advantage")
	}
}

func TestTeamAdviceBalanceMissingWorker(t *testing.T) {
	w := adviceBoard(t)
	w.available["claude"] = false
	w.team = newTeam("offline worker")
	w.team.acceptPlan(examplePlan)
	for i := range w.team.Steps {
		x := &w.team.Steps[i]
		x.Work.Agent, x.Review.Agent = "claude", "codex"
	}
	before := currentRoster(w.team.Steps)
	w.acceptAdvice()
	a, b := w.team.Steps[0], w.team.Steps[1]
	if a.Work.Agent == b.Work.Agent || a.Work.Agent == a.Review.Agent || b.Work.Agent == b.Review.Agent || a.Work.Agent == "claude" || b.Work.Agent == "claude" {
		t.Fatal(currentRoster(w.team.Steps))
	}
	w.acceptAdvice()
	for i, got := range currentRoster(w.team.Steps) {
		if got != before[i] {
			t.Fatal(i, got)
		}
	}
}
