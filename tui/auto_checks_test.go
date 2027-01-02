package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/acceptance"
	"lazynoodle/loop"
	"path/filepath"
	"strings"
	"testing"
)

func watchedTeam(dir string, r loop.PendingReviewItem, id acceptance.Identity) Workspace {
	w := teamTouchFixture(executing)
	w.runtimeDir = dir
	w.teamOpen = false
	x := &w.team.Steps[0]
	x.Work.ID = r.OrderID
	x.Work.Sent = true
	x.Head = id.Head
	x.Review.Sent = true
	x.Review.Done = true
	x.Verdict = verdict{Result: "pass", Head: x.Head}
	w.snapshot.PendingReviews = []loop.PendingReviewItem{r}
	w.snapshot.evidence = map[string]acceptance.Evidence{r.OrderID: {Identity: id, State: "missing"}}
	return w
}

func TestWatchGuards(t *testing.T) {
	r := loop.PendingReviewItem{OrderID: "one", SessionID: "s", WorktreeName: "branch"}
	id := acceptance.Identity{Order: "one", Session: "s", Head: "h", Tree: "branch", Base: "base", Contract: "digest"}
	fixture := func() Workspace {
		w := watchedTeam(t.TempDir(), r, id)
		if w.pollWatch() != nil {
			t.Fatal("enabled by default")
		}
		watch := w.checkTargets()
		watch.digest = id.Contract
		w.watch = &watch
		return w
	}
	for name, change := range map[string]func(*Workspace){
		"pause":          func(w *Workspace) { w.team.Paused = true },
		"new plan":       func(w *Workspace) { w.team.Plan.ID = "new" },
		"new head":       func(w *Workspace) { w.team.Steps[0].Head = "other" },
		"changed policy": func(w *Workspace) { w.watch.digest = "changed" },
		"busy":           func(w *Workspace) { w.checks.busy = "other" },
		"failed":         func(w *Workspace) { w.snapshot.evidence["one"] = acceptance.Evidence{Identity: id, State: "failed"} },
		"another head": func(w *Workspace) {
			w.snapshot.PendingReviews = append([]loop.PendingReviewItem{{OrderID: "unrelated"}}, r)
		},
		"risk":          func(w *Workspace) { w.team.Steps[0].Verdict.Result = "risk" },
		"no review":     func(w *Workspace) { w.team.Steps[0].Review.Done = false },
		"same reviewer": func(w *Workspace) { w.team.Steps[0].Review.Agent = w.team.Steps[0].Work.Agent },
		"session":       func(w *Workspace) { w.snapshot.PendingReviews[0].SessionID = "other" },
		"new project":   func(w *Workspace) { w.runtimeDir = "elsewhere" },
		"rework":        func(w *Workspace) { w.team.Steps[0].Work.ID = "one-r1" },
	} {
		w := fixture()
		change(&w)
		if w.pollWatch() != nil {
			t.Fatal(name)
		}
	}
	w := fixture()
	if w.pollWatch() == nil || w.pollWatch() != nil {
		t.Fatal("expected one run")
	}
	w = fixture()
	w.openChecks()
	w.checksKey("A")
	if w.watch != nil || w.pollWatch() != nil {
		t.Fatal("disable failed")
	}
}

func TestWatchPanelInput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, width := range []int{28, 42, 78, 120} {
			root := t.TempDir()
			path, err := ContractPath(root)
			if err != nil {
				t.Fatal(err)
			}
			if err = acceptance.Init(path); err != nil {
				t.Fatal(err)
			}
			w := teamTouchFixture(executing)
			w.teamOpen = width == 42 || width == 120
			w.runtimeDir = filepath.Join(root, ".noodle")
			w.width, w.height = width, 12
			w.rebuild()
			key := func(k tea.KeyPressMsg) {
				next, _ := w.Update(k)
				w = next.(Workspace)
				for _, line := range strings.Split(w.screen(), "\n") {
					if ansi.StringWidth(line) > width {
						t.Fatalf("width %d overflow %q", width, line)
					}
				}
			}
			key(tea.KeyPressMsg{Code: 'v', Text: "v"})
			a := tea.KeyPressMsg{Code: 'a', Text: "A", Mod: tea.ModShift}
			key(a)
			if w.checks.mode != "auto" || w.watch != nil {
				t.Fatal(w.checks)
			}
			key(tea.KeyPressMsg{Code: 'G', Text: "G"})
			key(tea.KeyPressMsg{Code: 'y', Text: "y"})
			if w.watch == nil || len(w.watch.orders) != 1 {
				t.Fatal(w.watch)
			}
			key(a)
			if w.watch != nil {
				t.Fatal("disable failed")
			}
		}
	}
}
