package tui

import (
	tea "charm.land/bubbletea/v2"
	"errors"
	"github.com/charmbracelet/x/ansi"
	"testing"
	"time"
)

func TestBoardEffects(t *testing.T) {
	for _, width := range []int{48, 100} {
		w := motionBoard(t, false)
		w.switchTo(0)
		w.snapshot.Active = nil
		w.width = width
		update := func(msg tea.Msg) tea.Cmd {
			t.Helper()
			m, c := w.Update(msg)
			w = m.(Workspace)
			checkTerminalSize(t, w)
			return c
		}
		drain := func() {
			t.Helper()
			for i := 0; i < 15 && w.motion.interval > 0; i++ {
				update(w.motion.ticket)
			}
			if w.motion.interval != 0 || w.motion.effects.active() {
				t.Fatal("timer did not stop")
			}
		}
		size := tea.WindowSizeMsg{Width: width, Height: 30}
		if update(size) == nil || w.motion.effects.logo != logoSpan {
			t.Fatal("no startup")
		}
		start := w.brand()
		update(w.motion.ticket)
		if w.brand() == start || ansi.Strip(w.brand()) != "LazyNoodle" {
			t.Fatal("brand geometry")
		}
		drain()
		update(size)
		if w.motion.effects.logo != 0 {
			t.Fatal("resize replayed logo")
		}
		update(tea.KeyPressMsg{Code: '4'})
		if w.motion.effects.focus == 0 {
			t.Fatal("focus transition")
		}
		drain()
		w.switchTo(0)
		w.snapshot.Active = []Session{{ID: "a", Status: "running"}}
		update(size)
		if w.motion.interval != time.Second/4 {
			t.Fatal("excess pulse rate")
		}
		first := w.liveStyle().Render("agent")
		for w.motion.frame < 3 && w.motion.interval > 0 {
			update(w.motion.ticket)
		}
		if first == w.liveStyle().Render("agent") {
			t.Fatal("missing breath")
		}
		stale := w.motion.ticket
		w.help = true
		update(size)
		if w.motion.interval != 0 || update(stale) != nil {
			t.Fatal("hidden clock")
		}
		w.help = false
		update(size)
		if w.motion.interval <= 0 || update(stale) != nil {
			t.Fatal("stale tick")
		}
		t.Setenv("LAZYNOODLE_MOTION", "off")
		update(w.motion.ticket)
		if w.motion.interval != 0 || w.motion.effects.active() {
			t.Fatal("off")
		}
	}
}

func TestResultRequiresObservedTransition(t *testing.T) {
	for state, want := range map[string]string{"done": "✓", "completed": "✓", "failed": "×", "cancelled": " ", "": " "} {
		w := motionBoard(t, false)
		w.motion.effects.started = true
		w.snapshot.Active = nil
		w.snapshot.History.Index = map[string]record{"a": {ID: "a", State: state}}
		w.observeBoard(w, snapshotMsg{})
		if w.resultMark() != " " {
			t.Fatal("replayed history")
		}
		before := w
		before.snapshot.History.Index = nil
		before.snapshot.Active = []Session{{ID: "a", Status: "running"}}
		w.observeBoard(before, snapshotMsg{})
		if ansi.Strip(w.resultMark()) != want {
			t.Fatal(state, w.resultMark())
		}
		w.motion.effects.advance(time.Second)
		if w.resultMark() != " " {
			t.Fatal("stuck result")
		}
	}
}

func TestInteractiveDemoMotion(t *testing.T) {
	t.Setenv("LAZYNOODLE_MOTION", "")
	d := NewDemo().Interactive()
	m, cmd := d.Update(tea.WindowSizeMsg{Width: 48, Height: 40})
	d = m.(Demo)
	if cmd == nil || d.board.client != nil || d.board.motion.interval != time.Second/4 {
		t.Fatal("demo clock")
	}
	tick, ok := cmd().(motionTick)
	if !ok {
		t.Fatal("non-animation command")
	}
	first := d.View().Content
	m, _ = d.Update(tick)
	d = m.(Demo)
	if first == d.View().Content {
		t.Fatal("no visible animation")
	}
	m, c := d.Update(tea.KeyPressMsg{Code: '8'})
	if c != nil || m.(Demo).board.motion.interval != 0 {
		t.Fatal("timer behind monitor")
	}
}

func TestResultDelayedArchive(t *testing.T) {
	for _, status := range []string{"running", "stuck"} {
		w := motionBoard(t, false)
		w.motion.effects.started = true
		w.snapshot.Active = []Session{{ID: "a", Status: status}}
		w.snapshot.History.Index = nil
		poll := func(state string) {
			before := w
			w.snapshot.Active = nil
			w.snapshot.History.Index = map[string]record{"a": {State: state}, "other": {State: "done"}}
			w.observeBoard(before, snapshotMsg{})
		}
		poll("")
		poll("unknown")
		if w.motion.effects.active() {
			t.Fatal("unconfirmed outcome")
		}
		poll("failed")
		if ansi.Strip(w.resultMark()) != "×" {
			t.Errorf("%s: missed delayed failure", status)
		}
		w.motion.effects.advance(time.Second)
		poll("failed")
		if w.motion.effects.active() {
			t.Fatal("replayed failure")
		}
	}
}

func TestBoardHiddenPulse(t *testing.T) {
	old := english
	SetEnglish(true)
	defer SetEnglish(old)
	t.Setenv("LAZYNOODLE_MOTION", "")
	w := NewDemo().board
	w.height = 40
	w.switchTo(0)
	w.focus = true
	w.motion.effects.started = true
	for _, width := range []int{28, 48, 28} {
		w.width = width
		m, _ := w.scheduleAnimation(nil)
		w = m.(Workspace)
		if (w.motion.interval > 0) != (width == 48) {
			t.Errorf("width %d: clock %s", width, w.motion.interval)
		}
	}
}

func TestResultArchiveExpiry(t *testing.T) {
	w := motionBoard(t, false)
	w.motion.effects.started = true
	w.snapshot.Active = []Session{{ID: "a", Status: "stuck"}}
	w.snapshot.History.Index = nil
	before := w
	w.snapshot.Active = nil
	for range 10 {
		w.observeBoard(before, snapshotMsg{})
		before = w
	}
	w.snapshot.History.Index = map[string]record{"a": {State: "done"}}
	w.observeBoard(before, snapshotMsg{})
	if w.motion.effects.active() || len(w.motion.effects.awaiting) != 0 {
		t.Fatal("replayed expired outcome")
	}
}

func TestResultInterruptedArchive(t *testing.T) {
	for _, mode := range []string{"exited", "poll error", "help", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			w := motionBoard(t, false)
			w.switchTo(0)
			w.motion.effects.started = true
			w.snapshot.Active = []Session{{ID: "a", Status: "running"}}
			update := func(s string, err error) {
				snap := w.snapshot
				snap.Active = nil
				snap.History.Index = map[string]record{"a": {State: s}}
				m, _ := w.Update(snapshotMsg{snapshot: snap, err: err})
				w = m.(Workspace)
			}
			switch mode {
			case "poll error":
				update("unknown", nil)
				update("", errors.New("temporary"))
			case "help":
				update("unknown", nil)
				w.help = true
				m, _ := w.scheduleAnimation(nil)
				w = m.(Workspace)
				w.help = false
			default:
				update(mode, nil)
			}
			if w.motion.interval != 0 || w.resultMark() != " " {
				t.Fatal("premature effect")
			}
			update("failed", nil)
			if (ansi.Strip(w.resultMark()) == "×") != (mode != "cancelled") {
				t.Fatalf("unexpected result %q", w.resultMark())
			}
		})
	}
}

func TestResultArrivesBehindHelp(t *testing.T) {
	w := motionBoard(t, false)
	w.switchTo(0)
	w.motion.effects.started = true
	w.snapshot.Active = []Session{{ID: "a", Status: "running"}}
	apply := func(msg tea.Msg) { m, _ := w.Update(msg); w = m.(Workspace) }
	poll := func(state string) {
		snap := w.snapshot
		snap.Active = nil
		snap.History.Index = map[string]record{"a": {State: state}}
		apply(snapshotMsg{snapshot: snap})
	}
	poll("unknown")
	apply(tea.KeyPressMsg{Code: '?'})
	poll("failed")
	poll("failed")
	if !w.help || w.motion.interval != 0 {
		t.Fatal("hidden clock")
	}
	apply(tea.KeyPressMsg{Code: tea.KeyEsc})
	if w.help || ansi.Strip(w.resultMark()) != "×" || w.motion.interval == 0 {
		t.Fatal("lost delayed failure")
	}
	w.motion.effects.advance(time.Second)
	poll("failed")
	if w.resultMark() != " " {
		t.Fatal("replayed failure")
	}
}
