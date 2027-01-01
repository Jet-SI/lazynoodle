package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func TestAutomaticRoutingAndOverride(t *testing.T) {
	oldP, oldM, oldR := providers, models, routes
	defer func() { providers, models, routes = oldP, oldM, oldR }()
	Configure("codex", "default")
	routes = map[string]string{"test": "agy", "ui": "claude", "review": "claude"}
	var e TaskEditor
	e.OpenNew()
	e.HandleKey(tea.KeyPressMsg{Text: "测试", Code: '测'})
	if providers[e.provider] != "agy" {
		t.Fatal(e)
	}
	e.field = fieldProvider
	e.HandleKey(tea.KeyPressMsg{Code: tea.KeyLeft})
	e.field = fieldPrompt
	e.HandleKey(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if providers[e.provider] != "claude" {
		t.Fatal("manual override lost")
	}
	e.OpenNew()
	e.prompt = "界面"
	e.route()
	if providers[e.provider] != "claude" {
		t.Fatal(e)
	}
	for range 5 {
		e.HandleKey(tea.KeyPressMsg{Code: tea.KeyF2})
	}
	if e.prompt != "界面" {
		t.Fatal(e.prompt)
	}
}
func TestGraphCollapse(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 107, 31
	w.snapshot.History.Records = []record{{Order: "one", ID: "abc", Title: "demo"}}
	w.switchTo(1)
	w.choose(0)
	n := len(w.rows)
	if n < 2 {
		t.Fatal(n)
	}
	w.graphKey("space")
	if len(w.rows) != 1 || !strings.Contains(w.rows[0].Title, "▸") {
		t.Fatal(w.rows)
	}
	w.graphKey("space")
	if len(w.rows) != n {
		t.Fatal(w.rows)
	}
}

func TestRouteBoundaries(t *testing.T) {
	for text, want := range map[string]string{"latest preview": "build", "update contest dialog": "ui", "UI: align": "ui", "检查UI布局": "ui", "add regression tests": "test", "reviews for UI": "review", "preview tests": "test", "audit trail": "review", "修复浮窗": "ui"} {
		if got := routeKind(text, "execute"); got != want {
			t.Errorf("%q = %s want %s", text, got, want)
		}
	}
}

func TestTemplateKeepsProviderAndEdits(t *testing.T) {
	oldP, oldM, oldR := providers, models, routes
	defer func() { providers, models, routes = oldP, oldM, oldR }()
	Configure("codex", "default")
	routes = map[string]string{"test": "agy", "ui": "claude", "build": "codex"}
	var e TaskEditor
	e.OpenNew()
	key := func(code rune) { e.HandleKey(tea.KeyPressMsg{Code: code}) }
	e.field = fieldProvider
	key(tea.KeyRight)
	e.field = fieldPrompt
	key(tea.KeyF2)
	if providers[e.provider] != "claude" {
		t.Fatal("F2 changed manual selection")
	}
	key(tea.KeyF3)
	if providers[e.provider] != "codex" {
		t.Fatal("auto route not restored")
	}
	key(tea.KeyF2)
	e.HandleKey(tea.KeyPressMsg{Code: 'a', Text: "abc"})
	if providers[e.provider] != "claude" {
		t.Fatal("typed text reset UI template")
	}
	key(tea.KeyF2)
	if !strings.HasSuffix(e.prompt, "abc") || strings.Contains(e.prompt, "界面") || providers[e.provider] != "agy" {
		t.Fatal(e.prompt)
	}
	key(tea.KeyF2)
	key(tea.KeyF2)
	if e.prompt != "abc" {
		t.Fatal(e.prompt)
	}
}

func TestResumeDraftWithoutSubmitting(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 90, 28
	press12(&w, "n")
	v, _ := w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w = v.(Workspace)
	w.taskEditor.prompt = "first\n第二行"
	w.taskEditor.manual = true
	key := func(code rune) {
		v, c := w.Update(tea.KeyPressMsg{Code: code})
		if c != nil {
			t.Fatal("unexpected command")
		}
		w = v.(Workspace)
	}
	key(tea.KeyEsc)
	if w.taskEditor.open || !strings.Contains(w.screen(), "F4") {
		t.Fatal("no draft")
	}
	key(tea.KeyF4)
	if w.draft != nil || !w.taskEditor.open || w.taskEditor.prompt != "first\n第二行" || !w.taskEditor.manual {
		t.Fatal(w.taskEditor)
	}
}

func TestDraftProjectIsolation(t *testing.T) {
	oldP, oldM := providers, models
	defer func() { providers, models = oldP, oldM }()
	Configure("codex", "default")
	drafts := Drafts{}
	a := NewWorkspace(Options{RuntimeDir: "one/.noodle"})
	a.draft = &TaskEditor{open: true, prompt: "private", provider: 1}
	a.SaveDraft(drafts)
	Configure("claude", "default")
	b := NewWorkspace(Options{RuntimeDir: "two/.noodle"})
	b.LoadDraft(drafts)
	if b.draft != nil {
		t.Fatal("draft leaked")
	}
	a.draft = nil
	a.LoadDraft(drafts)
	if a.draft == nil || providers[a.draft.provider] != "claude" || a.draft.prompt != "private" {
		t.Fatal("draft changed")
	}
}
