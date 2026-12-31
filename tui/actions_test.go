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
