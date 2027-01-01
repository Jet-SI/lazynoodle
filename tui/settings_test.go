package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestSettingsPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	s, err := openSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.width, s.height = 28, 10
	key := func(k rune) { s.input(tea.KeyPressMsg{Code: k}) }
	for _, k := range "lljlljl" {
		key(k)
	}
	s.input(tea.PasteMsg{Content: "abc\n123"})
	if s.draft != "" {
		t.Fatal("control characters allowed")
	}
	s.input(tea.PasteMsg{Content: "model-2.0:beta"})
	key(tea.KeyEnter)
	if _, err := os.Stat(s.file); !os.IsNotExist(err) {
		t.Fatal("saved without s")
	}
	key('s')
	want := Defaults{Language: "zh", Agent: "claude", Model: "model-2.0:beta"}
	if d, err := ReadDefaults(); err != nil || d != want {
		t.Fatal(d, err, s.notice)
	}
	if st, err := os.Stat(s.file); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	key('k')
	key('l')
	if s.d.Model != "" {
		t.Fatal("model leaked")
	}
	if !s.input(tea.MouseClickMsg{Button: tea.MouseLeft, X: 12, Y: 7}) {
		t.Fatal("tap back")
	}
	if d, _ := ReadDefaults(); d != want {
		t.Fatal("cancel overwrote settings")
	}
	if err := os.WriteFile(s.file, []byte("studio = false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if s.save() == nil {
		t.Fatal("overwrote concurrent edit")
	}
	if _, err := os.Stat(filepath.Join(dir, "lazynoodle", "tui.toml")); !os.IsNotExist(err) {
		t.Fatal("unexpected tui.toml")
	}
}
func TestSettingsRoute(t *testing.T) {
	d := Defaults{Agent: "agy", Model: "custom"}
	for _, v := range [][4]string{{"", "", "agy", "custom"}, {"claude", "", "claude", "default"}, {"agy", "", "agy", "custom"}, {"agy", "project", "agy", "project"}, {"", "gpt", "codex", "gpt"}} {
		if a, m := d.Route(v[0], v[1]); a != v[2] || m != v[3] {
			t.Fatal(v, a, m)
		}
	}
}
func TestSettingsOverlay(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, sz := range [][2]int{{28, 10}, {44, 39}, {110, 30}} {
			w := NewDemo().board
			w.width, w.height = sz[0], sz[1]
			send := func(key rune) { next, _ := w.update(tea.KeyPressMsg{Code: key}); w = next.(Workspace) }
			if w.compactTerminal() {
				send('9')
			} else {
				send(tea.KeyF9)
			}
			if w.settings == nil {
				t.Fatal(sz)
			}
			send('n')
			if w.taskEditor.open {
				t.Fatal("leaked input")
			}
			lines := strings.Split(w.screen(), "\n")
			if len(lines) != w.height || !strings.Contains(ansi.Strip(w.screen()), tr("偏好设置", "Settings")) {
				t.Fatal(sz, w.screen())
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > w.width {
					t.Fatal(sz, line)
				}
			}
			w.height = 9
			send('s')
			if _, err := os.Stat(w.settings.file); !os.IsNotExist(err) {
				t.Fatal("hidden save")
			}
			w.height = sz[1]
			send(tea.KeyEsc)
			if w.settings != nil {
				t.Fatal("not closed")
			}
		}
	}
}

func TestRetiredLayoutPreference(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s, err := openSettings()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(s.file), 0700); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"true", "false"} {
		if err = os.WriteFile(s.file, []byte("studio = "+value+"\nlanguage = \"zh\"\nagent = \"codex\"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		old, err := openSettings()
		if err != nil || old.d.Language != "zh" || old.d.Agent != "codex" {
			t.Fatal(old, err)
		}
		if err = old.save(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(s.file)
		if err != nil || strings.Contains(string(data), "studio") {
			t.Fatal(string(data), err)
		}
	}
}
