package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func phoneFixture(t *testing.T) Workspace {
	w := NewWorkspace(Options{RuntimeDir: filepath.Join(t.TempDir(), ".noodle")})
	w.width, w.height = 45, 39
	s := failedFixture()
	s.Orders[0].Title = "监控 · 历史问题筛选"
	s.Orders[0].Stages[0].Provider = "agy"
	r := record{ID: "s1", Order: "execute-42", Title: "历史问题筛选", Agent: "agy", Step: "execute", State: "failed", Seconds: 338, Body: "missing dependency"}
	s.History.Records = []record{r}
	s.History.Index = map[string]record{"s1": r}
	w.snapshot = s
	w.ShowWorkflow()
	return w
}
func checkTerminalSize(t *testing.T, w Workspace) {
	t.Helper()
	lines := strings.Split(w.screen(), "\n")
	if len(lines) != w.height {
		t.Fatalf("%dx%d page %d: %d lines", w.width, w.height, w.page, len(lines))
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > w.width {
			t.Fatalf("%dx%d page %d overflow %q", w.width, w.height, w.page, ansi.Strip(line))
		}
	}
}
func TestPhoneWorkflow(t *testing.T) {
	w := phoneFixture(t)
	checkTerminalSize(t, w)
	s := ansi.Strip(w.screen())

	for _, str := range []string{"missing dependency", "agy", "8 "} {
		if !strings.Contains(s, str) {
			t.Fatal(str)
		}
	}
	press12(&w, "8")
	if w.monitor == nil {
		t.Fatal("8 did not open alerts")
	}
	press12(&w, "8")
	if w.monitor != nil {
		t.Fatal("8 did not close alerts")
	}
	w.point(tea.Mouse{X: 21, Y: 38}, 0)
	if !w.focus || w.rows[w.pos].ID != "s1" {
		t.Fatal("incorrect report", w.focus, w.pos)
	}
	w.point(tea.Mouse{X: 21, Y: 38}, 0)
	if w.focus {
		t.Fatal("report back")
	}
	w = phoneFixture(t)
	w.width = 68
	if w.portrait() {
		t.Fatal("desktop switched to portrait")
	}
}
func TestStudioLayout(t *testing.T) {
	old := english
	defer func() { english = old }()
	for _, en := range []bool{false, true} {
		english = en
		for _, size := range [][2]int{{34, 10}, {45, 39}, {67, 20}, {68, 20}, {100, 32}, {140, 40}} {
			w := phoneFixture(t)
			w.width, w.height = size[0], size[1]
			w.EnableStudio()
			for i, p := range studioPages {
				press12(&w, string(rune('1'+i)))
				if w.page != p {
					t.Fatalf("want %d got %d", p, w.page)
				}
				checkTerminalSize(t, w)
			}
			press12(&w, "1n")
			checkTerminalSize(t, w)
			if w.studio.menu != "new" {
				t.Fatal("missing task picker")
			}
			w.menuInput(tea.MouseClickMsg{X: w.width / 2, Y: (w.height-3-len(w.menuItems()))/2 + 3, Button: tea.MouseLeft})
			if !w.taskEditor.open || w.taskEditor.plan != "audit" {
				t.Fatal("audit choice", w.taskEditor.plan)
			}
			press12(&w, "8")
			model, _ := w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			w = model.(Workspace)
			if !w.teamOpen || w.team == nil || w.team.Template != 2 || w.team.Goal != "8" {
				t.Fatal("audit preview")
			}
			if w.monitor != nil {
				t.Fatal("editor lost numeric input")
			}
		}
	}
}

func TestPhoneAlerts(t *testing.T) {
	old := english
	defer func() { english = old }()
	for _, lang := range []bool{true, false} {
		english = lang
		for _, size := range [][2]int{{34, 14}, {45, 39}, {67, 21}} {
			w := phoneFixture(t)
			w.width, w.height = size[0], size[1]
			w.available = map[string]bool{"codex": true, "claude": true}
			past := record{ID: "old", Order: "past", Agent: "agy", State: "failed", Title: "历史测试", Body: strings.Repeat("示例错误\n", 80)}
			w.snapshot.History.Records = append(w.snapshot.History.Records, past)
			input := func(msg tea.Msg) {
				t.Helper()
				model, cmd := w.Update(msg)
				if cmd != nil {
					t.Fatal("pointer dispatched command")
				}
				w = model.(Workspace)
				checkTerminalSize(t, w)
			}
			tap := func(i int) {
				t.Helper()
				input(tea.MouseClickMsg{X: (2*i + 1) * w.width / 10, Y: w.height - 1, Button: tea.MouseLeft})
			}
			tap(3)
			if w.monitor == nil || len(w.alertButtons()) != 5 {
				t.Fatal("expected alert with replacement")
			}
			tap(2)
			if w.monitor == nil || w.monitor.confirm == nil {
				t.Fatal("no preview")
			}
			first := w.monitor.target
			tap(2)
			if w.monitor == nil || w.monitor.target != first {
				t.Fatal("double tap changed confirmation")
			}
			tap(3)
			if w.monitor.target == first {
				t.Fatal("target unchanged")
			}
			tap(4)
			if w.monitor.confirm != nil {
				t.Fatal("cancel")
			}
			tap(3)
			if !w.monitor.history {
				t.Fatal("no history")
			}
			tap(2)
			if w.monitor.detail == nil || w.monitor.detail.ID != "old" {
				t.Fatal("no report")
			}
			input(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
			if w.monitor.offset != 1 {
				t.Fatal("no scroll")
			}
			tap(3)
			if w.monitor.detail != nil {
				t.Fatal("back")
			}
			tap(4)
			if w.monitor != nil || w.pos != 0 {
				t.Fatal("underlying workflow changed")
			}
		}
	}
}
