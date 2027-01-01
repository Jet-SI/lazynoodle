package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

func hubFixture(t *testing.T, root string) string {
	t.Helper()
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".noodle.toml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestProjectHubDiscovery(t *testing.T) {
	dir := hubFixture(t, t.TempDir())
	child := hubFixture(t, filepath.Join(dir, "one"))
	hubFixture(t, filepath.Join(child, "nested"))
	other := hubFixture(t, t.TempDir())
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	hubFixture(t, filepath.Join(other, "sub"))
	if configuredProject(filepath.Join(link, "sub")) {
		t.Fatal("linked ancestor")
	}
	if err := os.Symlink(other, filepath.Join(child, ".noodle")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "noodle.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if CheckProjectTarget(child) == nil {
		t.Fatal("linked runtime")
	}
	bad := filepath.Join(dir, "bad")
	if err := os.Mkdir(bad, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, ".noodle.toml"), filepath.Join(bad, ".noodle.toml")); err != nil {
		t.Fatal(err)
	}
	items, err := discoverProjects(dir, projectHistory{Stars: []string{child, link}, Recent: []string{other, child}})
	if err != nil || len(items) != 3 || items[0].Root != child || !items[0].Starred || !items[0].Recent || items[1].Root != other || items[2].Root != dir {
		t.Fatal(items, err)
	}
	if _, err = discoverProjects(link, projectHistory{}); err == nil {
		t.Fatal("linked scan root")
	}
	if !probeProject(child).Offline {
		t.Fatal("missing runtime")
	}
}

func TestProjectHubHistory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	a := hubFixture(t, filepath.Join(dir, "a"))
	b := hubFixture(t, filepath.Join(dir, "b"))
	for _, root := range []string{a, b, a} {
		if err := NoteProject(root); err != nil {
			t.Fatal(err)
		}
	}
	history, file, err := readProjects()
	if err != nil || !slices.Equal(history.Recent, []string{a, b}) {
		t.Fatal(history, err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	h, err := NewProjectHub(dir)
	if err != nil {
		t.Fatal(err)
	}
	h.Init()
	press := func(code rune) { h.Update(tea.KeyPressMsg{Code: code}) }
	press(tea.KeyEnter)
	if h.Projects() != nil {
		t.Fatal("loading")
	}
	press('s')
	h.Update(projectResult{h.picker.seq, 0, projectSummary{Root: a, Offline: true}})
	press(tea.KeyEnter)
	if h.Projects() != nil || !h.picker.items[0].Starred {
		t.Fatal("offline or lost star")
	}
	saved, _, err := readProjects()
	if err != nil || !slices.Equal(saved.Stars, []string{a}) {
		t.Fatal(saved, err)
	}
	press('s')
	saved, _, err = readProjects()
	if err != nil || len(saved.Stars) != 0 {
		t.Fatal(saved, err)
	}
	press(tea.KeyDown)
	h.Update(projectResult{h.picker.seq, 1, projectSummary{Root: b}})
	press(tea.KeyEnter)
	if !slices.Equal(h.Projects(), []string{b, a}) {
		t.Fatal(h.Projects())
	}
	if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if NoteProject(a) == nil {
		t.Fatal("overwrote invalid history")
	}
}

func TestProjectHubCompact(t *testing.T) {
	old := english
	defer SetEnglish(old)
	var s Snapshot
	s.Orders = []snapshot.Order{{ID: "a", Status: "failed"}, {ID: "b", Status: "blocked"}}
	s.Active = []Session{{Status: "stuck"}}
	s.ActionNeeded = []string{"a", "a", "review"}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: "review"}}
	a := projectCounts("/a", s)
	if a.Alerts != 3 || a.Reviews != 1 || a.Running != 1 {
		t.Fatal(a)
	}
	h := &ProjectHub{}
	h.Update(tea.WindowSizeMsg{Width: 28, Height: 10})
	h.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(h.View().Content, ".noodle.toml") {
		t.Fatal("empty list")
	}
	h.picker.items = []projectSummary{a, a, {Root: "/b", Offline: true, Running: 50}, {Root: "/长目录长目录长目录长目录长目录长目录长目录/项目甲", Starred: true}}
	h.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		view := ansi.Strip(h.View().Content)
		if !strings.Contains(view, tr("运行 2  待审 2  告警 6", "Run 2  Rev 2  Alerts 6")) || !strings.Contains(view, ">* 项目甲") || !strings.Contains(view, "Enter") {
			t.Fatal(view)
		}
		lines := strings.Split(view, "\n")
		if len(lines) != 10 {
			t.Fatal(view)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > 28 {
				t.Fatal(line)
			}
		}
	}
	h.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if h.offset == 0 {
		t.Fatal("path scroll")
	}
}
