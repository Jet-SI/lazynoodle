package tui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPlanPreviewWaves(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := teamTouchFixture(preview)
		w.width = 30
		run := w.team
		run.Steps[0].WorkModel = "org/build"
		run.Steps[1].WorkModel = strings.Repeat("m", 128)
		if !reflect.DeepEqual(run.planWaves(), [][]int{{1, 2}, {3}}) {
			t.Fatal(run.planWaves())
		}
		lines := w.teamLines()
		for _, line := range lines {
			if ansi.StringWidth(line) > w.width-6 {
				t.Fatalf("overflow %q", line)
			}
		}
		body := ansi.Strip(strings.Join(lines, "\n"))
		for _, want := range []string{tr("第 1 波 · 可并行", "Wave 1 · Parallel"), tr("第 2 波 · 串行", "Wave 2 · Serial"), "org/build", "← [1 2]", "default"} {
			if !strings.Contains(body, want) {
				t.Fatalf("missing %s in %s", want, body)
			}
		}
		if err := run.togglePrerequisite(2, 1); err != nil || !reflect.DeepEqual(run.planWaves(), [][]int{{1}, {2}, {3}}) {
			t.Fatal(err, run.planWaves())
		}
		run = newTeam("demo")
		run.acceptPlan(`{"tasks":[{"role":"build","prompt":"a","files":["src"]},{"role":"ui","prompt":"b","files":["src/ui"]},{"role":"test","prompt":"c","files":[]}]}`)
		if !reflect.DeepEqual(run.planWaves(), [][]int{{1, 3}, {2}}) {
			t.Fatal(run.planWaves())
		}
	}
}
