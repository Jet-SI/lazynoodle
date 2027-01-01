package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestHubReloadAtomic(t *testing.T) {
	dir := t.TempDir()
	a, u := filepath.Join(dir, "accounts"), filepath.Join(dir, "usage")
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	first := `{"name":"first","agent":"A","state":"in","plan":"Free","limits":[]}`
	second := `{"name":"second","agent":"B","state":"out","plan":null,"limits":[]}`
	write(a, `{"version":1,"accounts":[`+first+","+second+`]}`)
	valid := `{"version":1,"days":1,"accounts":[]}`
	write(u, valid)
	stamp := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	if err := os.Chtimes(u, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	h := &ProjectHub{width: 28, height: 10}
	if err := h.ImportResources(a, u); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.View().Content, "01-02 03:04") {
		t.Fatal(h.View().Content)
	}
	key := func(k rune) tea.Cmd { _, cmd := h.Update(tea.KeyPressMsg{Code: k}); return cmd }
	write(a, `{"version":1,"accounts":[`+second+","+first+`]}`)
	write(u, "secret-not-json")
	old := h.resources
	cmd := key('r')
	if cmd == nil || key('r') != nil {
		t.Fatal("expected single flight")
	}
	h.Update(cmd())
	if !h.imports.resources.failed || h.resources != old || strings.Contains(h.View().Content, "secret") {
		t.Fatal(h.View().Content)
	}
	write(u, valid)
	cmd = key('r')
	key(tea.KeyRight)
	key('1')
	h.Update(cmd())
	if h.tab != 0 || h.imports.resources.failed || h.resources.entries[h.resources.pos].account.Name != "second" || h.resources.pos != 0 {
		t.Fatal(h.tab, h.resources)
	}
	key('5')
	write(a, `{"version":1,"accounts":[]}`)
	h.Update(key('r')())
	if len(h.resources.entries) != 0 || h.resources.pos != 0 {
		t.Fatal("empty import")
	}
}

func TestHubNeedsRefresh(t *testing.T) {
	h := &ProjectHub{width: 28, height: 10}
	path := filepath.Join(t.TempDir(), "needs.json")
	write := func(id string) {
		if err := os.WriteFile(path, []byte(`{"version":1,"needs":[{"id":"`+id+`","project":"/sample","task":"test","kind":"yes"}]}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("original")
	if err := h.ImportNeeds(path); err != nil {
		t.Fatal(err)
	}
	refresh := func() {
		_, cmd := h.Update(tea.KeyPressMsg{Code: 'r'})
		if cmd == nil {
			t.Fatal("no refresh")
		}
		h.Update(cmd())
	}
	write("replacement")
	refresh()
	if rows, i := h.list(); len(rows) != 1 || i != -1 || h.taskKey("enter") != nil {
		t.Fatal("stale selection", i)
	}
	h.taskKey("down")
	if h.cursor.Order != "replacement" {
		t.Fatal(h.cursor)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	refresh()
	if !h.imports.tasks.failed || len(h.external) != 1 || h.external[0].Order != "replacement" {
		t.Fatal(h.external)
	}
}

func TestHubWatch(t *testing.T) {
	h := &ProjectHub{tab: 2, width: 28, height: 10}
	if h.toggleWatch() != nil {
		t.Fatal("no file")
	}
	h.imports.needs = filepath.Join(t.TempDir(), "missing")
	_, cmd := h.Update(tea.KeyPressMsg{Code: 'w'})
	if cmd == nil || !h.imports.tasks.watching {
		t.Fatal("not armed")
	}
	tick := importTick{false, h.imports.tasks.generation}
	_, cmd = h.Update(tick)
	if cmd == nil || !h.imports.tasks.pending || h.imports.resources.pending {
		t.Fatal("refresh missing")
	}
	if h.toggleWatch() != nil || h.watchTick(tick) != nil {
		t.Fatal("did not disarm")
	}
	h.toggleWatch()
	if h.watchTick(tick) != nil {
		t.Fatal("stale timer accepted")
	}
}
