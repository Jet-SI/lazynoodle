package tui

import (
	"os"
	"strings"
	"testing"

	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

func triageFixture(t *testing.T) Workspace {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	w := phoneFixture(t)
	w.monitor = &monitor{}
	w.loadTriage()
	return w
}

func TestTriageArchiveRestore(t *testing.T) {
	for _, key := range []string{"a", "i"} {
		w := triageFixture(t)
		if w.monitorKey(key) != nil || len(w.incidents()) != 0 || len(w.visibleOrders(w.snapshot).Orders) != 0 {
			t.Fatal("not hidden", key)
		}
		file, err := w.triageFile()
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file.path)
		if err != nil || strings.Contains(string(data), "do it") || strings.Contains(string(data), "missing dependency") {
			t.Fatal("invalid state", err)
		}
		other := phoneFixture(t)
		other.loadTriage()
		if len(other.incidents()) != 1 {
			t.Fatal("leaked into another project")
		}
		w.triage = nil
		w.loadTriage()
		if len(w.triage) != 1 || w.triage["s1"].Ignored != (key == "i") {
			t.Fatal(w.triage)
		}
		w.monitorKey("h")
		checkTerminalSize(t, w)
		if len(w.issueRows()) != 1 {
			t.Fatal("live handoff missing from restore list")
		}
		w.monitorKey("enter")
		checkTerminalSize(t, w)
		if w.monitorKey("r") != nil || len(w.incidents()) != 1 {
			t.Fatal("not restored")
		}
		w.loadTriage()
		if len(w.triage) != 0 {
			t.Fatal("restore not persisted")
		}
	}
}

func TestTriageQueueAndGuards(t *testing.T) {
	w := triageFixture(t)
	w.monitorKey("a")
	s := w.snapshot
	s.Orders = append(s.Orders, snapshot.Order{ID: "next", Status: "queued"})
	s.Queue = []QueueItem{{ID: "execute-42", Prompt: "first"}, {ID: "next", Prompt: "second"}}
	w.snapshot = s
	v := w.visibleOrders(s)
	if len(v.Orders) != 1 || len(v.Queue) != 1 || v.Queue[0].Prompt != "second" {
		t.Fatal(v.Queue)
	}
	rows := w.originalQueueRows(rowsFor(v, 0))
	if len(rows) == 0 || rows[0].queue != 1 {
		t.Fatal(rows)
	}
	v.Orders[0].ID = "changed"
	v.Queue[0].ID = "changed"
	if s.Orders[0].ID != "execute-42" || s.Orders[1].ID != "next" || s.Queue[1].ID != "next" {
		t.Fatal("mutated original")
	}
	for name, change := range map[string]func(*Snapshot){
		"running":        func(s *Snapshot) { s.Orders[0].Status = "running" },
		"active":         func(s *Snapshot) { s.Active = []Session{{ID: "s1"}} },
		"busy":           func(s *Snapshot) { s.ActiveOrderIDs = []string{"execute-42"} },
		"pending":        func(s *Snapshot) { s.PendingReviews = []loop.PendingReviewItem{{OrderID: "execute-42"}} },
		"review session": func(s *Snapshot) { s.PendingReviews = []loop.PendingReviewItem{{SessionID: "s1"}} },
		"new session": func(s *Snapshot) {
			s.Orders[0].Stages[0].SessionID = "s2"
			s.History.events.terminal["execute-42"] = terminalEvent{failed: true, session: "s2"}
		},
	} {
		sample := failedFixture()
		change(&sample)
		if len(w.visibleOrders(sample).Orders) != 1 {
			t.Fatal(name)
		}
	}
}

func TestTriageDraftAndMissingOrder(t *testing.T) {
	for _, keys := range []string{"d", "ahd", "ih"} {
		w := triageFixture(t)
		for _, k := range keys {
			if w.monitorKey(string(k)) != nil {
				t.Fatal("unexpected dispatch")
			}
		}
		if keys == "ih" {
			w.snapshot = Snapshot{}
			w.monitorKey("enter")
			w.monitorKey("d")
			if w.taskEditor.open || w.monitor.detail == nil {
				t.Fatal("draft without source")
			}
			w.monitorKey("r")
			if len(w.triage) != 0 {
				t.Fatal("orphan could not be restored")
			}
			continue
		}
		if !w.taskEditor.open || w.taskEditor.edit || w.taskEditor.prompt != "do it" || w.monitor != nil {
			t.Fatal(w.taskEditor)
		}
	}
}

func TestTriageLabels(t *testing.T) {
	w := triageFixture(t)
	for reason, label := range map[string]string{"exit status 1": tr("异常退出", "Abnormal exit"), "deadline exceeded": tr("超时", "Timeout"), "permission denied": tr("权限受限", "Permission denied")} {
		w.snapshot.History.events.stages = map[string]stageRef{"s1": {Reason: reason}}
		if got := w.incidents()[0].reason; got != label {
			t.Fatal(got)
		}
	}
}

func TestTriageCorruptFile(t *testing.T) {
	w := triageFixture(t)
	w.monitorKey("a")
	file, err := w.triageFile()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file.path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	w.loadTriage()
	if len(w.incidents()) != 1 || w.statusLine == "" {
		t.Fatal("unreadable state hid a failure")
	}
	w.monitorKey("i")
	b, err := os.ReadFile(file.path)
	if err != nil || string(b) != "{" || len(w.triage) != 0 || w.monitor.notice == "" {
		t.Fatal("corrupt state overwritten")
	}
}

func TestTriageHistoricalSessionCannotBorrowPrompt(t *testing.T) {
	w := triageFixture(t)
	w.snapshot.History.Records = []record{{ID: "old", Order: "execute-42", State: "failed", Body: "never send this"}}
	w.monitorKey("h")
	w.monitorKey("a")
	if !w.triage.marked("execute-42", "old") || len(w.incidents()) != 1 {
		t.Fatal("wrong session hidden")
	}
	w.monitorKey("d")
	if w.taskEditor.open {
		t.Fatal("reused current prompt for older session")
	}
	w.monitorKey("r")
	if len(w.triage) != 0 {
		t.Fatal("failed to restore old session")
	}
}
