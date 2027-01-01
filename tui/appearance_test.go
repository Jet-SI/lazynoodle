package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestAppearancePanel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s, err := openSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.width = 28
	s.height = 10
	press := func(k rune) { s.input(tea.KeyPressMsg{Code: k}) }
	for _, k := range "jjjjljlq" {
		press(k)
	}
	if s.d.Palette != "ocean" || !s.capturing || s.d.Keys[0] != "" {
		t.Fatal(s)
	}
	press('N')
	if s.capturing || s.d.Keys[0] != "N" {
		t.Fatal(s)
	}
	for i := 0; i < 12; i++ {
		for _, line := range strings.Split(s.View().Content, "\n") {
			if ansi.StringWidth(line) > 28 {
				t.Fatal(line)
			}
		}
		press('j')
	}
	press('s')
	d, err := ReadDefaults()
	if err != nil || d != s.d {
		t.Fatal(d, err, s.notice)
	}
	got, err := d.mergedKeys(map[string]string{"A": "n", "B": "d"})
	if err != nil || got["A"] != "" || got["N"] != "n" || got["B"] != "d" {
		t.Fatal(got, err)
	}
}
func TestImportStaysDraft(t *testing.T) {
	w := NewWorkspace(Options{})
	w.OpenDraft("read this")
	if !w.taskEditor.open || w.taskEditor.prompt != "read this" || w.confirm != "" {
		t.Fatal("missing editor")
	}
}
