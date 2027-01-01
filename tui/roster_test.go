package tui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestRosterDraft(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		root := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", root)
		w := teamTouchFixture(preview)
		w.width = 28
		press := func(code rune) {
			t.Helper()
			m, cmd := w.Update(tea.KeyPressMsg{Code: code})
			w = m.(Workspace)
			if cmd != nil || w.team.Phase != preview || w.team.Sending != "" {
				t.Fatal("dispatch")
			}
			for _, line := range strings.Split(w.screen(), "\n") {
				if ansi.StringWidth(line) > 28 {
					t.Fatal(line)
				}
			}
		}
		press('e')
		if !strings.Contains(w.screen(), "ABC") {
			t.Fatal(w.screen())
		}
		press('m')
		for _, r := range "abcABC" {
			press(r)
		}
		press(tea.KeyTab)
		press('A')
		path := filepath.Join(root, "lazynoodle", "roster-a.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info, err)
		}
		if strings.Contains(string(data), w.team.Plan.ID) || strings.Contains(string(data), "Add API") || strings.Contains(string(data), "demo") || !strings.Contains(string(data), "abcABC") {
			t.Fatal(string(data))
		}
		press(tea.KeyEsc)
		w = teamTouchFixture(preview)
		w.width = 28
		w.team.Steps[0].Work.Agent = "agy"
		w.team.Steps[0].Review.Agent = "codex"
		w.team.Steps[0].Work.Prompt = "other task"
		w.team.Steps[1].WorkModel = "old"
		before := w.team.Steps[0]
		press('e')
		press('a')
		got := w.editor.draft.Steps[0]
		if got.Work.Agent != "codex" || got.Review.Agent != "claude" || got.WorkModel != "abcABC" || got.Work.Prompt != "other task" || got.Work.ID != before.Work.ID || w.editor.draft.Steps[1].WorkModel != "" || !reflect.DeepEqual(w.team.Steps[0], before) {
			t.Fatal(got)
		}
		press(tea.KeyEsc)
		if !reflect.DeepEqual(w.team.Steps[0], before) {
			t.Fatal("leaked draft")
		}
		press('e')
		press('a')
		press(tea.KeyEnter)
		body := ansi.Strip(strings.Join(w.teamLines(), "\n"))
		if w.editing() || !strings.Contains(body, "codex → claude") || !strings.Contains(body, "abcABC") || !reflect.DeepEqual(w.team.Steps[2].After, []int{1, 2}) {
			t.Fatal(body)
		}
	}
}

func TestRosterSlots(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w := teamTouchFixture(preview)
	w.startEditing()
	e := w.editor
	e.rosterKey("B")
	e.draft.Steps[0].WorkModel = "custom"
	e.rosterKey("B")
	e.rosterKey("b")
	if e.draft.Steps[0].WorkModel != "" {
		t.Fatal("overwritten without confirmation")
	}
	e.draft.Steps[0].WorkModel = "custom"
	e.rosterKey("B")
	e.rosterKey("B")
	e.draft.Steps[0].WorkModel = ""
	e.rosterKey("b")
	if e.draft.Steps[0].WorkModel != "custom" {
		t.Fatal(e.notice)
	}
	e.draft.Steps = e.draft.Steps[:1]
	e.draft.Steps[0].WorkModel = "keep"
	for _, k := range []string{"b", "c"} {
		e.rosterKey(k)
		if e.draft.Steps[0].WorkModel != "keep" || e.notice == "" {
			t.Fatal(k, e.notice)
		}
	}
}

func TestRosterRejectUnsafe(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	path, err := rosterPath("a", true)
	if err != nil {
		t.Fatal(err)
	}
	const entry = `{"worker":"codex","model":"","reviewer":"claude"}`
	for _, bad := range []string{"[]", "[" + entry + "][]", strings.Repeat("x", 4097), "[" + strings.Repeat(entry+",", 6) + entry + "]",
		"[" + strings.Replace(entry, "codex", "unknown", 1) + "]",
		"[" + strings.Replace(entry, "claude", "codex", 1) + "]",
		"[" + strings.Replace(entry, `""`, `"bad model"`, 1) + "]",
		"[" + strings.Replace(entry, "{", `{"prompt":"oops",`, 1) + "]"} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readRoster("a"); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := rosterPath("../escape", true); err == nil {
		t.Fatal("path traversal")
	}
	w := teamTouchFixture(preview)
	if err := os.Symlink(path, filepath.Join(filepath.Dir(path), "roster-b.json")); err != nil {
		t.Fatal(err)
	}
	if saveRoster("b", w.team.Steps) == nil {
		t.Fatal("symlink")
	}
	w.team.Steps[2].WorkModel = "bad model"
	if saveRoster("c", w.team.Steps) == nil {
		t.Fatal("invalid draft")
	}
}
