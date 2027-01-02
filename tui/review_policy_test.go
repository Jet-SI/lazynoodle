package tui

import (
	"slices"
	"testing"
)

func TestWriteScopes(t *testing.T) {
	for _, bad := range []string{"/tmp/file", "../file", "foo/../x", "src/**", "a//b", "src\nfile", ""} {
		if validScope([]string{bad}) {
			t.Fatal(bad)
		}
	}
	if overlap([]string{"src"}, []string{"src2"}) || overlap(nil, []string{}) || !overlap(nil, nil) {
		t.Fatal("scope boundaries")
	}
	a := newTeam("demo")
	a.acceptPlan(`{"tasks":[{"role":"build","prompt":"implement service","files":["src"]},{"role":"ui","prompt":"add view","files":["Src/view"]},{"role":"test","prompt":"test docs","files":[]},{"role":"build","prompt":"update metadata"}]}`)
	if a.Phase != preview || !slices.Equal(a.Steps[1].Serialized, []int{1}) || len(a.Steps[2].After) != 0 || !slices.Equal(a.Steps[3].After, []int{2}) {
		t.Fatalf("%+v", a)
	}
}

func TestVerdictAndMergeGuard(t *testing.T) {
	const pass = `{"head":"abc","verdict":"pass","summary":"tested"}`
	for _, body := range []string{pass + "{}", pass + " trailing", `{"head":"abc","verdict":"changes","verdict":"pass","summary":"fix"}`, `{"head":"abc","verdict":"pass","summary":""}`} {
		if parseVerdict(body, "abc").Result != "risk" {
			t.Fatal(body)
		}
	}
	if parseVerdict(pass, "def").Result != "risk" {
		t.Fatal("stale")
	}
	a := newTeam("demo")
	a.acceptPlan(examplePlan)
	a.Phase = executing
	x := &a.Steps[0]
	x.Head = "abc"
	if _, blocked := a.mergeWarning(x.Work.ID, "abc"); !blocked {
		t.Fatal("unchecked")
	}
	x.Verdict = parseVerdict(pass, "abc")
	if _, blocked := a.mergeWarning(x.Work.ID, "abc"); blocked {
		t.Fatal("valid verdict")
	}
	if _, blocked := a.mergeWarning(x.Work.ID, "def"); !blocked {
		t.Fatal("changed head")
	}
	a.Strict = false
	if _, blocked := a.mergeWarning(x.Work.ID, "def"); blocked {
		t.Fatal("legacy run")
	}
}

func TestRevisionLimit(t *testing.T) {
	for _, mode := range []string{"enabled", "default", "unknown", "audit", "invalid", "removed"} {
		a := newTeam("demo")
		a.acceptPlan(examplePlan)
		a.Phase = executing
		a.Rework = mode != "default"
		x := &a.Steps[0]
		if mode == "unknown" {
			x.Files = nil
		}
		if mode == "audit" {
			a.Template = 2
		}
		s := supervisedBoard()
		body := `{"head":"abc","verdict":"changes","summary":"fix"}`
		if mode == "invalid" {
			body = "not JSON"
		}
		s.History.Index = map[string]record{"r": {Body: body}}
		x.WorkModel = "custom"
		original := x.Work.ID
		for i, suffix := range []string{"-r1", "-r2", ""} {
			x.Work.Sent = true
			x.Head = "abc"
			x.Review.Sent = true
			x.Review.Done = true
			s.History.events.terminal[x.Review.ID] = terminalEvent{session: "r"}
			old := x.Work.ID
			a.assess(s, x, mode != "removed")
			if mode != "enabled" || i == 2 {
				if a.Phase != halted || len(x.Rounds) != i || x.Work.ID != old {
					t.Fatal(mode, i)
				}
				break
			}
			if x.model() != "custom" || x.Work.ID != original+suffix || x.Review.ID != x.Work.ID+"-check" || x.Head != "" || x.Work.Sent || x.Rounds[i].Work.ID != old {
				t.Fatal(mode, i)
			}
			if _, blocked := a.mergeWarning(old, "abc"); !blocked {
				t.Fatal("superseded")
			}
		}
	}
}

func TestVerdictSingleJSONFence(t *testing.T) {
	const risk = `{"head":"abc","verdict":"risk","summary":"inspect"}`
	const fenced = "\x60\x60\x60json\r\n" + risk + "\r\n\x60\x60\x60"
	if v := parseVerdict(fenced, "abc"); v.Head != "abc" || v.Result != "risk" || v.Summary != "inspect" {
		t.Fatal(v)
	}
	for _, body := range []string{"extra " + fenced, fenced + "extra", fenced + fenced, fenced[:len(fenced)-3], "\x60\x60\x60json\n" + risk + risk + "\n\x60\x60\x60"} {
		if v := parseVerdict(body, "abc"); v.Head != "" || v.Result != "risk" {
			t.Fatal(v)
		}
	}
	if v := parseVerdict(fenced, "def"); v.Head != "" {
		t.Fatal(v)
	}
}
