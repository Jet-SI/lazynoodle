package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/tui"
)

func TestProjectRoutesEditor(t *testing.T) {
	_, snapshot := routeFixture(t)
	dir := filepath.Dir(snapshot)
	root := t.TempDir()
	path := filepath.Join(dir, "new.toml")
	for _, en := range []bool{true, false} {
		tui.SetEnglish(en)
		h := &tui.ProjectHub{}
		opt := projectOptions{dir: root, accounts: snapshot, routes: path}
		if err := configureRoutes(h, &opt); err != nil {
			t.Fatal(err)
		}
		if err := h.ImportResources(opt.accounts, ""); err != nil {
			t.Fatal(err)
		}
		h.Update(tea.WindowSizeMsg{Width: 28, Height: 10})
		check := func(s string) {
			t.Helper()
			view := ansi.Strip(h.View().Content)
			if !strings.Contains(view, s) || strings.Count(view, "\n") >= 10 {
				t.Fatalf("%q missing or overflow: %s", s, view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > 28 {
					t.Fatal(line)
				}
			}
		}
		press := func(keys ...rune) {
			for _, k := range keys {
				h.Update(tea.KeyPressMsg{Code: k})
			}
		}
		edit := func(name string) {
			press(tea.KeyEnter)
			h.Update(tea.PasteMsg{Content: filepath.Join(dir, "profile "+name)})
			check("profile " + name)
			press(tea.KeyEnter)
		}
		press('e')
		edit("a")
		press(tea.KeyRight)
		edit("b")
		press('p')
		check("codex → b")
		press(tea.KeyLeft, 'f')
		check("codex → a")
		press('s')
		check("TOML")
		press(tea.KeyEsc)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("cancel wrote config")
		}
		press('s', 'y')
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info, err)
		}
		read := func() accountRoutes {
			cfg, err := readRoutes(root, path)
			if err != nil {
				t.Fatal(err)
			}
			return cfg
		}
		if read().Pin["codex"] != "a" {
			t.Fatal("pin missing")
		}
		press('a', 's', 'y')
		if read().Pin["codex"] != "" {
			t.Fatal("pin retained")
		}
		check("codex → b")
		reopen := projectOptions{dir: root, routes: path}
		if err := configureRoutes(&tui.ProjectHub{}, &reopen); err != nil || reopen.accounts != snapshot {
			t.Fatal(err, reopen)
		}
		press('f', 's')
		bootstrapWrite(t, path, "# external change")
		press('y')
		if b, _ := os.ReadFile(path); string(b) != "# external change" {
			t.Fatal("overwrote external edit")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProjectRoutesStaleAndUntrusted(t *testing.T) {
	tui.SetEnglish(true)
	defer tui.SetEnglish(false)
	path, snapshot := routeFixture(t)
	root := t.TempDir()
	h := &tui.ProjectHub{}
	opt := projectOptions{dir: root, routes: path}
	if err := configureRoutes(h, &opt); err != nil {
		t.Fatal(err)
	}
	if err := h.ImportResources(snapshot, ""); err != nil {
		t.Fatal(err)
	}
	h.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	stale := time.Now().Add(-time.Hour)
	if err := os.Chtimes(snapshot, stale, stale); err != nil {
		t.Fatal(err)
	}
	for _, r := range "esy" {
		h.Update(tea.KeyPressMsg{Code: r})
	}
	if !strings.Contains(h.View().Content, "15 min") {
		t.Fatal(h.View().Content)
	}
	for _, o := range []projectOptions{{dir: root, routes: path, accounts: path}, {dir: root, routes: filepath.Join(root, "new"), accounts: snapshot}, {dir: root, routes: filepath.Join(filepath.Dir(path), "new")}} {
		if configureRoutes(h, &o) == nil {
			t.Fatal(o)
		}
	}
}
