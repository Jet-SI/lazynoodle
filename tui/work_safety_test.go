package tui

import (
	tea "charm.land/bubbletea/v2"
	"encoding/json"
	"lazynoodle/loop"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkImportLimitsAndCorruptSibling(t *testing.T) {
	for _, suffix := range []string{`"usd":0`, `"USD":0`, `"uſd":0`, `"usd":null`, `"\u0075sd":0`, `"attempts":3`, `"unknown":1`} {
		input := strings.TrimSuffix(workExample, "}") + "," + suffix + "}"
		if _, err := decodeWork(strings.NewReader(input)); err == nil {
			t.Fatal(suffix)
		}
	}
	if _, err := decodeWork(strings.NewReader(workExample)); err != nil {
		t.Fatal(err)
	}
	root, s, a := workFixture(t)
	valid, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	broken, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(s.ticket(broken.Plan.ID).path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := s.tickets()
	if err == nil || !strings.Contains(err.Error(), broken.Plan.ID) || len(list) != 1 || list[0].Plan.ID != valid.Plan.ID {
		t.Fatal(list, err)
	}
}
func TestWorkRevisionQueue(t *testing.T) {
	root, s, a := workFixture(t)
	run, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	run.Phase = executing
	run.Started = time.Now()
	x := &run.Steps[0]
	old := x.Work.ID
	x.Rounds = []previousRound{{Work: x.Work}}
	x.Work.ID += "-r1"
	if err = s.save(run); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".noodle")
	orders := []loop.PendingReviewItem{{OrderID: old}, {OrderID: x.Work.ID}, {OrderID: "other"}}
	data, _ := json.Marshal(map[string]any{"items": orders})
	if err = os.WriteFile(filepath.Join(dir, "pending-review.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	live, err := VerificationQueue(root)
	if err != nil || len(live) != 2 || live[0].OrderID != x.Work.ID {
		t.Fatal(live, err)
	}
	w := NewWorkspace(Options{RuntimeDir: dir})
	w.snapshot.PendingReviews = orders
	w.snapshot.loadEvidence(root, "main", "")
	w.rows = []row{entry(record{Order: old})}
	w.openChecks()
	if w.checkIndex() != 0 || w.checks.order != x.Work.ID || w.checksKey("r") == nil {
		t.Fatal(w.checks)
	}
	if len(w.snapshot.PendingReviews) != 3 {
		t.Fatal("changed pending review list")
	}
	if err = os.Remove(s.path); err != nil {
		t.Fatal(err)
	}
	if live, err = VerificationQueue(root); err != nil || len(live) != 3 {
		t.Fatal("skipped unverified order")
	}
}
func TestWorkDeliveryDecision(t *testing.T) {
	root, s, a := workFixture(t)
	run, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	x := &run.Steps[0]
	x.WorkSession = "session"
	x.Verdict.Result = "pass"
	run.Phase = finished
	for _, decision := range []string{"merged", "rejected"} {
		idx := eventIndex{decisions: map[string]string{"session:session": decision}}
		w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
		w.snapshot.History.events = idx
		if run.deliveryLabel(idx) != w.workLabel(run) || run.deliveryLabel(idx) == run.workState() {
			t.Fatal(decision)
		}
	}
}
func TestPoolTouch(t *testing.T) {
	root, s, a := workFixture(t)
	if _, err := s.add(root, a); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
	w.width = 40
	w.height = 32
	w.openWork()
	tap := func(x, y int) { w.workInput(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}) }
	first := w.pool.items[0]
	for len(w.pool.items) <= w.checkHeight() {
		w.pool.items = append(w.pool.items, first)
	}
	for range w.checkHeight() {
		tap(26, 31)
	}
	if w.pool.pos != w.checkHeight() {
		t.Fatal("last item unreachable")
	}
	tap(6, (w.height-1-w.checkHeight()-2)/2+1)
	if !w.pool.detail {
		t.Fatal("tap did not open")
	}
	tap(37, 31)
	if !w.pool.armed {
		t.Fatal("no confirmation")
	}
	tap(37, 31)
	if w.pool.armed || w.pool.note != "" {
		t.Fatal("double tap dispatch")
	}
	tap(1, 31)
	tap(37, 31)
	if w.pool.editor == nil {
		t.Fatal("new ticket")
	}
	tap(37, 31)
	if w.pool.editor.field != 1 {
		t.Fatal("next")
	}
	tap(1, 31)
	if w.pool.editor != nil {
		t.Fatal("close")
	}
}
