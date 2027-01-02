package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWelcomeLayout(t *testing.T) {
	for _, en := range []bool{true, false} {
		for _, size := range [][2]int{{28, 10}, {45, 39}, {80, 24}, {120, 14}} {
			w := welcome{width: size[0], height: size[1], en: en}
			top, left, step := w.layout()
			for i := 0; i < welcomeCount; i++ {
				m, cmd := w.Update(tea.MouseClickMsg{X: left + 2, Y: top + 3 + i*step, Button: tea.MouseLeft})
				v := m.(welcome)
				if v.choice != i || (cmd != nil) != (i == 0) || v.editing != (i != 0) {
					t.Fatal(v)
				}
				v.path = strings.Repeat("目录 a", 60)
				for _, state := range []welcome{w, v, {en: en, width: w.width, height: w.height, report: v.path}} {
					lines := strings.Split(state.View().Content, "\n")
					if len(lines) != w.height {
						t.Fatal(size)
					}
					for _, line := range lines {
						if ansi.StringWidth(line) > w.width {
							t.Fatal(line)
						}
					}
				}
			}
		}
	}
}
func TestWelcomeKeys(t *testing.T) {
	w := welcome{width: 28, height: 10}
	send := func(msg tea.Msg) bool {
		m, cmd := w.Update(msg)
		w = m.(welcome)
		_ = w.View()
		return cmd != nil
	}
	key := func(code rune) bool { return send(tea.KeyPressMsg{Code: code}) }
	if !key('1') || w.quitting {
		t.Fatal(w)
	}
	key(tea.KeyDown)
	if key(tea.KeyRight) || !w.editing || key(tea.KeyEnter) {
		t.Fatal(w)
	}
	send(tea.PasteMsg{Content: "~/我的 项目"})
	send(tea.PasteMsg{Content: "\nunsafe"})
	send(tea.WindowSizeMsg{Width: 27, Height: 10})
	if key(tea.KeyEnter) {
		t.Fatal("hidden submit")
	}
	send(tea.WindowSizeMsg{Width: 28, Height: 10})
	key(tea.KeyBackspace)
	if w.path != "~/我的 项" || !key(tea.KeyEnter) {
		t.Fatal(w)
	}
	send(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	key(tea.KeyEsc)
	key('3')
	if w.path != "" || !key(tea.KeyEnter) || w.choice != 2 {
		t.Fatal(w)
	}
	w.report = strings.Repeat("test\n", 30)
	w.editing = false
	key('j')
	if w.scroll != 1 {
		t.Fatal(w)
	}
	key(tea.KeyEsc)
	if w.report != "" || w.scroll != 0 || !key('q') || !w.quitting {
		t.Fatal(w)
	}
}
func TestWelcomeDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	if !needsWelcome(dir) {
		t.Fatal(dir)
	}
	for _, input := range []string{"~/a", "a", filepath.Join(dir, "a")} {
		if path, err := welcomePath(dir, input); err != nil || path != filepath.Join(dir, "a") {
			t.Fatal(path, err)
		}
	}
	cfg := filepath.Join(dir, ".noodle.toml")
	if err := os.Symlink("missing", cfg); err != nil {
		t.Fatal(err)
	}
	if needsWelcome(dir) {
		t.Fatal("masked broken symlink")
	}
	if err := os.WriteFile(filepath.Join(dir, "missing"), []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	if needsWelcome(dir) {
		t.Fatal("masked invalid config")
	}
}

func TestWelcomeReportActionsRequireConfirmation(t *testing.T) {
	for _, path := range []string{"", "项目 A"} {
		w := welcome{width: 28, height: 10, choice: 2, report: "checks", path: path, scroll: 1}
		m, cmd := w.Update(tea.KeyPressMsg{Code: 'c'})
		v := m.(welcome)
		if cmd != nil || !v.editing || v.choice != 1 || v.path != filepath.Clean(path) || v.scroll != 0 || v.report != "" {
			t.Fatal(v)
		}
		v.report = "error"
		m, cmd = v.Update(tea.MouseClickMsg{Button: tea.MouseLeft, Y: 1, X: 2})
		v = m.(welcome)
		if cmd != nil || v.choice != 2 || !v.editing || v.path != filepath.Clean(path) || v.report != "" {
			t.Fatal(v)
		}
	}
}

func TestWelcomeSetupRecovery(t *testing.T) {
	for _, en := range []bool{false, true} {
		w := welcome{en: en, width: 28, height: 10}
		m, cmd := w.Update(tea.KeyPressMsg{Code: '4'})
		v := m.(welcome)
		if cmd != nil || v.choice != welcomeSetup || !v.editing || v.path != "." {
			t.Fatal(v)
		}
		_, cmd = v.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd == nil {
			t.Fatal("missing handoff to interactive wizard")
		}
		for _, msg := range []tea.Msg{tea.KeyPressMsg{Code: 'u'}, tea.MouseClickMsg{Button: tea.MouseLeft, Y: 1, X: w.setupColumn()}} {
			w.report = "offline"
			w.choice = 2
			w.path = "~/项目 A"
			m, cmd = w.Update(msg)
			v = m.(welcome)
			if cmd != nil || v.choice != welcomeSetup || !v.editing || v.report != "" || v.path != w.path {
				t.Fatal(v)
			}
			v.report = "failed"
			m, cmd = v.Update(tea.KeyPressMsg{Code: 'd'})
			if cmd != nil || m.(welcome).choice != 2 || m.(welcome).path != w.path {
				t.Fatal(m)
			}
		}
	}
}
