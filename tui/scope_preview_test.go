package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestScopePreviewStrictRules(t *testing.T) {
	for _, tc := range []struct {
		a, b []string
		want bool
	}{
		{nil, nil, true},
		{nil, []string{"a"}, true},
		{nil, []string{}, false},
		{[]string{}, []string{}, false},
		{[]string{}, []string{"."}, false},
		{[]string{"."}, []string{"a"}, true},
		{[]string{"src"}, []string{"src2/a"}, false},
		{[]string{"src/a"}, []string{"src/b"}, false},
		{[]string{"src/a"}, []string{"SRC/A"}, true},
		{[]string{"src"}, []string{"SRC/sub/a"}, true},
	} {
		if overlap(tc.a, tc.b) != tc.want || overlap(tc.b, tc.a) != tc.want {
			t.Errorf("overlap(%#v, %#v) want %v in both directions", tc.a, tc.b, tc.want)
		}
	}
}

func scopePreviewBody(run *teamRun) string {
	var lines []string
	run.previewLines(func(line string) { lines = append(lines, ansi.Strip(line)) })
	return strings.Join(lines, "\n")
}

func TestScopePreviewAttribution(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		run := newTeam("demo")
		run.acceptPlan(`{"tasks":[
			{"role":"build","prompt":"a","files":["one"]},
			{"role":"build","prompt":"b","files":["two","two"]},
			{"role":"build","prompt":"c","files":["one","two","two"],"after":[1]},
			{"role":"build","prompt":"d","files":["one","two"]},
			{"role":"test","prompt":"e","files":[]},
			{"role":"build","prompt":"f"}
		]}`)
		if run.Phase != preview {
			t.Fatal(run.Problem)
		}
		run.serializeWrites()
		for i, want := range [][]int{nil, nil, {2}, {3}, nil, {4}} {
			if !slices.Equal(run.Steps[i].Serialized, want) {
				t.Fatalf("step %d generated %v, want %v", i+1, run.Steps[i].Serialized, want)
			}
		}
		if !slices.Equal(run.Steps[2].After, []int{1, 2}) {
			t.Fatal(run.Steps[2].After)
		}
		body := scopePreviewBody(run)
		auto := tr("自动串行", "Auto-serial")
		for _, want := range []string{"← [1]", "#3 ← #2 · " + auto + " · " + tr("同一路径 two", "Same path two"), "#4 ← #3", "#6 ← #4", tr("#6 写入范围未知", "#6 write scope unknown")} {
			if strings.Count(body, want) != 1 {
				t.Fatalf("expected once %q in %s", want, body)
			}
		}
		if strings.Count(body, auto) != 3 || strings.Contains(body, "#3 ← #1") {
			t.Fatal(body)
		}
		if err := run.togglePrerequisite(2, 1); err != nil {
			t.Fatal(err)
		}
		if err := run.togglePrerequisite(3, 2); err == nil {
			t.Fatal("removed required edge")
		}
	}
}

func TestScopePreviewNarrow(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := teamTouchFixture(preview)
		w.width = 26
		w.team = newTeam("demo")
		w.team.acceptPlan(`{"tasks":[
			{"role":"build","prompt":"a"},
			{"role":"build","prompt":"b"},
			{"role":"build","prompt":"c","files":["Src"]},
			{"role":"build","prompt":"d","files":["src/目录/long_file_name.go"]},
			{"role":"test","prompt":"e","files":[]}
		]}`)
		if w.team.Phase != preview {
			t.Fatal(w.team.Problem)
		}
		lines := w.teamLines()
		for _, line := range lines {
			if ansi.StringWidth(line) > w.width-6 {
				t.Fatalf("overflow %q", line)
			}
		}
		body := ansi.Strip(strings.Join(lines, ""))
		auto := tr("自动串行", "Auto-serial")
		for _, want := range []string{
			"#2 ← #1 · " + auto + " · " + tr("双方写入范围未知", "Both write scopes unknown"),
			"#3 ← #2 · " + auto + " · " + tr("#2 写入范围未知", "#2 write scope unknown"),
			"#4 ← #3 · " + auto + " · " + tr("父目录冲突 ", "Parent directory conflict ") + "src/目录/long_file_name.go ↔ Src",
			tr("只读", "Read-only"),
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("missing %q in %s", want, body)
			}
		}
		if strings.Count(body, auto) != 3 {
			t.Fatal(body)
		}
	}
}

func TestScopePreviewTracksEditedEdges(t *testing.T) {
	run := newTeam("demo")
	run.acceptPlan(`{"tasks":[
		{"role":"build","prompt":"a","files":["src/a.go"]},
		{"role":"build","prompt":"b","files":["lib/b.go"]},
		{"role":"build","prompt":"c","files":["lib","src"]}
	]}`)
	if run.Phase != preview {
		t.Fatal(run.Problem)
	}
	before := scopePreviewBody(run)
	for _, want := range []string{"#3 ← #1", "src ↔ src/a.go", "#3 ← #2", "lib ↔ lib/b.go"} {
		if strings.Count(before, want) != 1 {
			t.Fatalf("expected once %q in %s", want, before)
		}
	}
	if err := run.togglePrerequisite(2, 1); err != nil {
		t.Fatal(err)
	}
	after := scopePreviewBody(run)
	if strings.Contains(after, "#3 ← #1") || strings.Contains(after, "src/a.go") ||
		!strings.Contains(after, "#3 ← #2") || !strings.Contains(after, "lib ↔ lib/b.go") {
		t.Fatal(after)
	}
}
