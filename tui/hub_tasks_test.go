package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

func TestHubJump(t *testing.T) {
	root := hubFixture(t, filepath.Join(t.TempDir(), "demo"))
	var s Snapshot
	s.Active = []Session{{ID: "one", Provider: "a"}, {ID: "two", Provider: "b", Status: "stuck"}}
	s.Orders = []snapshot.Order{{ID: "task1", Status: "running"}, {ID: "task2", Status: "failed"}}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: "r1", SessionID: "s1"}, {OrderID: "r2", SessionID: "s2"}}
	s.ActionNeeded = []string{"task2", "r2", "task2"}
	for _, tc := range []struct {
		key            rune
		page           int
		order, session string
	}{{'2', 1, "task2", ""}, {'3', 2, "r2", "s2"}, {'4', 1, "", "two"}} {
		h := &ProjectHub{width: 28, height: 10}
		h.picker.items = []projectSummary{{Root: "offline", Offline: true}, projectCounts(root, s)}
		press := func(key rune) { h.Update(tea.KeyPressMsg{Code: key}) }
		press(tc.key)
		press(tea.KeyDown)
		for _, line := range strings.Split(h.View().Content, "\n") {
			if ansi.StringWidth(line) > 28 {
				t.Fatal(line)
			}
		}
		press(tea.KeyEnter)
		if h.Target() == nil || h.Projects()[0] != root {
			t.Fatal(tc, h.cursor)
		}
		w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
		w.HubTarget = h.Target()
		model, _ := w.Update(snapshotMsg{snapshot: s})
		w = model.(Workspace)
		r := w.rows[w.pos]
		if w.page != tc.page || r.Order != tc.order || r.ID != tc.session || w.HubTarget != nil {
			t.Fatal(tc, w.page, r)
		}
		if tc.key == '3' {
			s2 := s
			s2.PendingReviews = append([]loop.PendingReviewItem(nil), s.PendingReviews...)
			s2.PendingReviews[1].StageIndex++
			w.HubTarget = h.Target()
			model, _ = w.Update(snapshotMsg{snapshot: s2})
			w = model.(Workspace)
			if w.page != 4 || w.statusLine == "" {
				t.Fatal("stale review")
			}
		}
	}
}
func TestHubRefreshIdentity(t *testing.T) {
	h := &ProjectHub{width: 28, height: 10, tab: 2}
	a := projectSummary{Root: "a", tasks: []hubTask{{hubKey: hubKey{"a", "review", "r", "s", 0}}}}
	b := projectSummary{Root: "b", tasks: []hubTask{{hubKey: hubKey{"b", "review", "r", "s", 0}}}}
	h.picker = projectPicker{open: true, items: []projectSummary{{Root: "a", Loading: true}, b}, pending: 1, next: 2}
	h.move(0)
	h.Update(projectResult{0, 0, a})
	if rows, i := h.list(); len(rows) != 2 || i != 1 {
		t.Fatal(rows, i)
	}
	h.picker.items[1].Offline = true
	if _, i := h.list(); i != -1 || h.taskKey("enter") != nil {
		t.Fatal(i)
	}
	h.taskKey("down")
	if h.cursor.Root != "a" {
		t.Fatal(h.cursor)
	}
}
func TestHubImport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "needs.json")
	h := &ProjectHub{width: 28, height: 10}
	for _, bad := range []string{`{"version":2,"needs":[]}`, `{"version":1,"need":{}}`, `{"version":1,"needs":[{}]}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if h.ImportNeeds(path) == nil {
			t.Fatal(bad)
		}
	}
	data := `{"version":1,"needs":[{"id":"abc","project":"/tmp/test","kind":"question","task":"private","asked":"tea?","command":"never"}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.ImportNeeds(path); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.View().Content, "tea?") || h.taskKey("enter") != nil || h.Projects() != nil {
		t.Fatal(h.View().Content)
	}
	var out bytes.Buffer
	if err := h.WriteJSON(&out); err != nil || !strings.Contains(out.String(), `"kind":"openfactory"`) || strings.Contains(out.String(), "private") || strings.Contains(out.String(), "tea?") {
		t.Fatal(err, out.String())
	}
}
