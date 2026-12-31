package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTogglePrerequisiteRebuildsLaterEdges(t *testing.T) {
	run := newTeam("demo")
	run.acceptPlan(`{"tasks":[
		{"role":"build","prompt":"first","files":["a"]},
		{"role":"build","prompt":"second","files":["b"]},
		{"role":"test","prompt":"third","files":["a"],"after":[2]}
	]}`)
	want := *run
	want.Steps = slices.Clone(run.Steps)
	want.Steps[1].After = []int{1}
	want.Steps[2].After = []int{2}
	want.Steps[2].Serialized = nil
	if err := run.togglePrerequisite(2, 1); err != nil || !reflect.DeepEqual(run, &want) {
		t.Fatalf("add: %v, steps: %+v", err, run.Steps)
	}
	if err := run.togglePrerequisite(2, 1); err != nil {
		t.Fatal(err)
	}
	last := run.Steps[2]
	if len(run.Steps[1].After) != 0 || !slices.Equal(last.After, []int{1, 2}) || !slices.Equal(last.Serialized, []int{1}) {
		t.Fatalf("remove: %+v", run.Steps)
	}
}

func TestTogglePrerequisiteRequiredEdges(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, manual := range []bool{false, true} {
			plan := func() *teamRun {
				run := &teamRun{Strict: true, Phase: preview, Steps: make([]teamStep, 3)}
				run.Steps[1].Files = []string{}
				run.Steps[2].After = []int{2}
				if manual {
					run.Steps[2].After = []int{1, 2}
				}
				run.serializeWrites()
				return run
			}
			run, want := plan(), plan()
			err := run.togglePrerequisite(3, 1)
			if err == nil || !strings.Contains(err.Error(), tr("串行", "require")) || !reflect.DeepEqual(run, want) {
				t.Fatalf("manual=%v english=%v: %v, steps: %+v", manual, en, err, run.Steps)
			}
		}
	}
}

func TestTogglePrerequisiteValidation(t *testing.T) {
	for _, phase := range []teamPhase{proposed, planning, executing, finished, halted, preview} {
		run := &teamRun{Phase: phase, Steps: make([]teamStep, 3)}
		for _, pair := range [][2]int{{0, 1}, {4, 1}, {2, 0}, {2, -1}, {2, 2}, {2, 3}, {2, 1}} {
			if phase == preview && pair == [2]int{2, 1} {
				continue
			}
			if run.togglePrerequisite(pair[0], pair[1]) == nil || !reflect.DeepEqual(run.Steps, make([]teamStep, 3)) {
				t.Fatalf("phase=%v pair=%v: %+v", phase, pair, run.Steps)
			}
		}
	}
}

func TestTogglePrerequisiteLegacyPlan(t *testing.T) {
	run := &teamRun{Phase: preview, Steps: make([]teamStep, 2)}
	run.Steps[1].After = []int{1}
	if err := run.togglePrerequisite(2, 1); err != nil || len(run.Steps[1].After) != 0 {
		t.Fatalf("legacy removal: %v, steps: %+v", err, run.Steps)
	}
}
