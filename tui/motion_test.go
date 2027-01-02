package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func motionBoard(t *testing.T, team bool) Workspace {
	t.Helper()
	for _, name := range []string{"LAZYNOODLE_MOTION", "SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT"} {
		t.Setenv(name, "")
	}
	w := NewDemo().board
	w.width, w.height = 100, 30
	w.snapshot.Active = w.snapshot.Active[:1]
	w.snapshot.PendingReviews = nil
	w.snapshot.History = archive{}
	w.rebuild()
	if team {
		w.rows = []row{
			{key: "dep:plan", record: record{Title: "规划 Plan", State: "done"}},
			{key: "dep:other", deps: []int{0}, record: record{Title: "等待 Other", State: "waiting"}},
			{key: "dep:stream", deps: []int{0}, record: record{Title: "执行 Stream", ID: "stream", State: "running"}},
		}
		w.pos = 1
	}
	return w
}

func TestMotionRate(t *testing.T) {
	w := motionBoard(t, false)
	if d := w.motionInterval(); d*12 < time.Second || d*12 > time.Second+12*time.Nanosecond {
		t.Fatal(d)
	}
	for _, name := range []string{"SSH_TTY", "SSH_CONNECTION", "SSH_CLIENT"} {
		t.Setenv(name, "remote")
		if w.motionInterval() != time.Second/4 {
			t.Fatal(name)
		}
		t.Setenv(name, "")
	}
	w.width = 48
	if w.motionInterval() != time.Second/4 {
		t.Fatal("phone rate")
	}
	t.Setenv("LAZYNOODLE_MOTION", "OFF")
	m, c := w.scheduleAnimation(nil)
	if c != nil || m.(Workspace).animationPending {
		t.Fatal("disabled")
	}
}

func TestMotionClock(t *testing.T) {
	w := motionBoard(t, false)
	schedule := func(want bool) {
		t.Helper()
		m, c := w.scheduleAnimation(nil)
		w = m.(Workspace)
		if (c != nil) != want {
			t.Fatalf("command expected %t, interval %v", want, w.motion.interval)
		}
	}
	tick := func(id motionTick, want bool) {
		t.Helper()
		m, c := w.Update(id)
		w = m.(Workspace)
		if (c != nil) != want {
			t.Fatalf("ticket %d rearm expected %t", id, want)
		}
	}
	schedule(true)
	first := w.motion.ticket
	schedule(false)
	tick(first, true)
	tick(first, false)
	if w.motion.frame != 1 || w.shimmerIndex != 0 {
		t.Fatal("duplicate or shared tick")
	}
	stale := w.motion.ticket
	w.help = true
	schedule(false)
	if w.animationPending || w.motion.interval != 0 {
		t.Fatal("hidden")
	}
	w.help = false
	schedule(true)
	tick(stale, false)
	if w.motion.frame != 0 {
		t.Fatal("stale frame")
	}
	stale = w.motion.ticket
	w.width = 48
	schedule(true)
	tick(stale, false)
	t.Setenv("LAZYNOODLE_MOTION", "off")
	tick(w.motion.ticket, false)
	if len(w.motion.paths) > 0 || w.motion.interval != 0 {
		t.Fatal("off")
	}
	t.Setenv("LAZYNOODLE_MOTION", "")
	schedule(true)
	w.snapshot.Active = nil
	schedule(false)
	tick(w.motion.ticket, false)
	if w.animationPending {
		t.Fatal("idle")
	}
}

func TestMotionTargets(t *testing.T) {
	w := motionBoard(t, false)
	if got := w.runningRows(); !slices.Equal(got, []bool{false, true, true, false, false, false, false}) {
		t.Fatal(got)
	}
	for _, status := range []string{"stuck", "spawning", "done", "queued", "review", "failed"} {
		w.snapshot.Active[0].Status = status
		if slices.Contains(w.runningRows(), true) {
			t.Fatal(status)
		}
	}
	w.snapshot.Active[0].Status = "running"
	w.rows[2].parent = "past:old"
	if w.runningRows()[2] {
		t.Fatal("history")
	}
	w = motionBoard(t, true)
	if got := w.runningRows(); !slices.Equal(got, []bool{false, false, true}) {
		t.Fatal(got)
	}
	w.snapshot.Active[0].ID = "unrelated"
	if _, cmd := w.scheduleAnimation(nil); cmd != nil {
		t.Fatal("unrelated activity")
	}
	w = motionBoard(t, false)
	w.width, w.height = 28, 10
	w.pos = len(w.rows) - 1
	if _, cmd := w.scheduleAnimation(nil); cmd != nil {
		t.Fatal("offscreen phone row")
	}
	w = motionBoard(t, true)
	if paths := w.dependencyPaths(60, 2, w.runningRows()); len(paths) > 0 {
		t.Fatal("offscreen dependency")
	}
	w = motionBoard(t, false)
	if paths := w.graphPaths(60, 2, w.runningRows()); len(paths) > 0 {
		t.Fatal("offscreen fork")
	}
}

func TestMotionPreservesGraph(t *testing.T) {
	for _, team := range []bool{false, true} {
		w := motionBoard(t, team)
		_, width, h := w.cols()
		base := w.drawGraph(width, h)
		m, c := w.scheduleAnimation(nil)
		w = m.(Workspace)
		if c == nil || len(w.motion.paths) == 0 || len(w.motion.paths[0]) < 2 {
			t.Fatal(team, w.motion.paths)
		}
		previous := base
		for frame := range 4 {
			w.motion.frame = uint64(frame)
			lines := w.drawGraph(width, h)
			if slices.Equal(lines, previous) {
				t.Fatal("static", team, frame)
			}
			for i, line := range lines {
				if ansi.Strip(line) != ansi.Strip(base[i]) {
					t.Fatal("wire changed", team, i)
				}
				selected := i < 5
				if team {
					if g, ok := w.cardLayout(width, h); ok {
						start := g.nodes[w.pos].y + g.oy
						selected = i >= start && i < start+g.cardH
					} else {
						selected = i/w.depPitch(h) == w.pos
					}
				}
				if selected && line != base[i] {
					t.Fatal("selection changed", team, i)
				}
			}
			previous = lines
		}
	}
}

func TestMotionSizes(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, team := range []bool{false, true} {
			for _, size := range [][2]int{{28, 10}, {48, 40}, {100, 30}} {
				w := motionBoard(t, team)
				w.width, w.height = size[0], size[1]
				if team {
					w.pos = 2
				}
				m, c := w.scheduleAnimation(nil)
				w = m.(Workspace)
				if c == nil {
					t.Fatal("missing animation", team, size)
				}
				for frame := range 2 {
					w.motion.frame = uint64(frame)
					lines := strings.Split(w.screen(), "\n")
					if len(lines) != w.height {
						t.Fatal(size, len(lines))
					}
					for _, line := range lines {
						if ansi.StringWidth(line) != w.width {
							t.Fatal(team, en, size, ansi.Strip(line))
						}
					}
					if w.compactTerminal() {
						_, width, h := w.cols()
						graph := ansi.Strip(strings.Join(w.drawGraph(width, h), "\n"))
						if strings.Contains(graph, "•") != (frame == 0) {
							t.Fatal("indicator", graph)
						}
					}
				}
			}
		}
	}
}
