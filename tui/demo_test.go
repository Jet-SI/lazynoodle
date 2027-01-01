package tui

import (
	"encoding/json"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
	"os"
	"strings"
	"testing"
)

// Record actual terminal frames with synthetic sessions, never a developer's logs.
func TestDemo(t *testing.T) {
	dst := os.Getenv("LAZYNOODLE_CAST")
	if dst == "" {
		t.Skip("set LAZYNOODLE_CAST to a new file")
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	old := english
	SetEnglish(true)
	defer SetEnglish(old)
	w := NewWorkspace(Options{RuntimeDir: "relay/.noodle"})
	w.width, w.height = 124, 31
	w.snapshot.Mode = "supervised"
	w.studio.on = true
	w.snapshot.Branch = "main"
	w.snapshot.LoopState = "running"
	for i, id := range []string{"parser", "layout", "suite"} {
		provider := []string{"codex", "claude", "agy"}[i]
		title := []string{"Stream parser", "Task dialog", "Regression"}[i]
		step := []string{"execute", "execute", "verify"}[i]
		w.snapshot.Active = append(w.snapshot.Active, Session{ID: id, Provider: provider, Title: title, Status: "running", DurationSeconds: []int64{82, 53, 29}[i], TaskKey: step, CurrentAction: []string{"Parsing session events", "Rendering narrow layouts", "Testing order transitions"}[i]})
		w.snapshot.Orders = append(w.snapshot.Orders, snapshot.Order{ID: id, Title: title, Status: "active", Stages: []snapshot.Stage{{SessionID: id, Provider: provider, TaskKey: step, Status: "active"}}})
		w.snapshot.ActiveOrderIDs = append(w.snapshot.ActiveOrderIDs, id)
	}
	w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: "docs", Title: "Install guide", Provider: "codex", Reason: "Ready for review", SessionID: "readme"}}
	w.snapshot.History.Records = []record{{ID: "last", Order: "search", Title: "Search filters", State: "done", Agent: "codex", Decision: "merged"}}
	press12(&w, "2")
	if err := enc.Encode(map[string]int{"version": 2, "width": w.width, "height": w.height}); err != nil {
		t.Fatal(err)
	}
	frame := func(at float64) {
		text := "\x1b[?25l\x1b[2J\x1b[H" + strings.ReplaceAll(w.screen(), "\n", "\r\n")
		if err := enc.Encode([]any{at, "o", text}); err != nil {
			t.Fatal(err)
		}
	}
	frame(0)
	w.choose(3)
	frame(1.6)
	press12(&w, "<<")
	frame(2.8)
	w.openMenu("commands")
	frame(4)
	press12(&w, "tm")
	frame(5.2)
	w.studio.menu = ""
	w.team = newTeam("Ship reconnect support with offline coverage")
	w.team.Plan.ID = "ln-demo"
	w.team.acceptPlan(`{"tasks":[{"role":"build","prompt":"Implement reconnects"},{"role":"ui","prompt":"Show connection state"},{"role":"test","prompt":"Cover offline recovery","after":[1,2]}]}`)
	w.teamOpen = true
	frame(6.4)
	press12(&w, "e")
	frame(8.4)
	w.editor = nil
	w.teamOpen = false
	w.team = nil
	press12(&w, "5")
	w.patchTitle = "docs"
	w.patch = "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1,4 +1,7 @@\n # Relay\n \n-Run the installer.\n+## Install\n+\n+Download the archive for your platform.\n+Verify the checksum before installing.\n "
	frame(10.4)
	w.closePatch()
	press12(&w, "2")
	frame(12.8)
}
