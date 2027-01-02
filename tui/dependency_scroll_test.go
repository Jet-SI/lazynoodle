package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestDependencyDetailScroll(t *testing.T) {
	for _, compact := range []bool{false, true} {
		w := forkBoard(t)
		w.graph.compact = compact
		w.height = 40
		for i := 1; i <= 80; i++ {
			w.rows[2].Body += fmt.Sprintf("段落 %02d\n", i)
		}
		l, width, h := w.cols()
		layout, cards := w.cardLayout(width, h)
		top := w.depGraphHeight(layout, cards, h)
		wheel := tea.MouseWheelMsg{X: l + 6, Y: w.navHeight() + top + 3, Button: tea.MouseWheelDown}
		send := func(msg tea.Msg) {
			next, _ := w.Update(msg)
			w = next.(Workspace)
			if w.pos != 2 || w.focus || w.graph.dx != 0 || w.graph.dy != 0 {
				t.Fatal("selection or pan changed", compact, w.pos)
			}
		}
		view := func() string { return ansi.Strip(strings.Join(w.drawGraph(width, h), "\n")) }
		base := view()
		send(wheel)
		if w.scroll != 3 || !strings.Contains(view(), "段落 04") || strings.Contains(view(), "段落 01") {
			t.Fatal(compact, w.scroll, view())
		}
		send(tea.KeyPressMsg{Code: tea.KeyPgDown})
		if w.scroll <= 3 {
			t.Fatal("page down")
		}
		send(tea.KeyPressMsg{Code: tea.KeyPgUp})
		wheel.Button = tea.MouseWheelUp
		send(wheel)
		if view() != base {
			t.Fatal("did not return to start")
		}
		wheel.Button = tea.MouseWheelDown
		for range 35 {
			send(wheel)
		}
		if !strings.Contains(view(), "段落 80") {
			t.Fatal(view())
		}
		w.rows[2].Body = "short"
		send(wheel)
		if !strings.Contains(view(), "short") {
			t.Fatal(view())
		}
		w.choose(1)
		if w.scroll != 0 {
			t.Fatal("selection retained scroll")
		}
	}
}

func TestDependencyShortWindowAndPaging(t *testing.T) {
	w := forkBoard(t)
	w.width = 130
	w.rows[w.pos].Body = "正文测试"
	for h := 16; h < 30; h++ {
		w.height = h
		_, width, height := w.cols()
		lines := w.drawGraph(width, height)
		if len(lines) > height || !strings.Contains(ansi.Strip(strings.Join(lines, "\n")), "正文测试") {
			t.Fatal(h, lines)
		}
		for _, k := range []rune{tea.KeyPgDown, tea.KeyPgUp} {
			next, _ := w.Update(tea.KeyPressMsg{Code: k})
			w = next.(Workspace)
			if w.pos != 2 || w.scroll != 0 {
				t.Fatal(h, k, w.pos, w.scroll)
			}
		}
	}
}
func TestDependencyBothAxes(t *testing.T) {
	w := forkBoard(t)
	w.width, w.height = 100, 25
	for i := 0; i < 3; i++ {
		w.rows = append(w.rows, row{key: fmt.Sprint("dep:x", i), deps: []int{0}})
	}
	w.rows = append(w.rows, row{key: "dep:join", deps: []int{1, 2, 3, 4, 5, 6}})
	w.choose(0)
	l, _, _ := w.cols()
	wheel := tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: l + 9, Y: w.navHeight() + 3}
	send := func() { next, _ := w.Update(wheel); w = next.(Workspace) }
	send()
	if w.graph.dy == 0 || w.graph.dx != 0 {
		t.Fatal(w.graph)
	}
	dy := w.graph.dy
	wheel.Mod = tea.ModShift
	send()
	if w.graph.dy != dy || w.graph.dx == 0 {
		t.Fatal(w.graph)
	}
	dx := w.graph.dx
	wheel.Mod = 0
	wheel.Button = tea.MouseWheelLeft
	send()
	if w.graph.dx == dx || w.graph.dy != dy || w.pos != 0 {
		t.Fatal(w.graph)
	}
}
func TestDependencyResizeAndSpatialKeys(t *testing.T) {
	w := forkBoard(t)
	send := func(m tea.Msg) { next, _ := w.Update(m); w = next.(Workspace) }
	l, width, h := w.cols()
	layout, _ := w.cardLayout(width, h)
	x, y := l+12, w.navHeight()+1+layout.height
	send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y - 4})
	send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y - 4})
	g, _ := w.cardLayout(width, h)
	if g.height != layout.height-4 || w.graph.dragging || w.pos != 2 {
		t.Fatal(g.height, w.graph)
	}
	for _, k := range []struct {
		code rune
		mod  tea.KeyMod
		pos  int
	}{
		{tea.KeyUp, 0, 0}, {tea.KeyDown, 0, 2}, {tea.KeyLeft, tea.ModShift, 1}, {tea.KeyRight, tea.ModShift, 2}, {tea.KeyRight, tea.ModShift, 3},
	} {
		send(tea.KeyPressMsg{Code: k.code, Mod: k.mod})
		if w.pos != k.pos || w.focus {
			t.Fatal(k, w.pos)
		}
	}
	press12(&w, "+")
	if !w.zoom || w.focus || strings.Contains(ansi.Strip(w.screen()), "PgUp/") {
		t.Fatal("graph zoom")
	}
	press12(&w, "+")
	send(tea.KeyPressMsg{Code: tea.KeyRight})
	press12(&w, "+")
	if !w.focus || !w.zoom {
		t.Fatal("reading zoom")
	}
}
func TestDependencyFoldsOnlyGoal(t *testing.T) {
	w := forkBoard(t)
	w.height = 42
	for _, label := range []string{"原始需求（仅作上下文）", "Original request (context only)"} {
		w.rows[0].Body = "sensitive context\n\nmore context"
		r := &w.rows[w.pos]
		r.Body = "assignment\n\n" + label + "\n" + w.rows[0].Body + "\n\nwrite restrictions"
		r.promptOnly = true
		r.Action = "active command"
		view := func() string { return ansi.Strip(strings.Join(w.drawDependencies(60, 32), "\n")) }
		if s := view(); strings.Contains(s, "more context") || !strings.Contains(s, "write restrictions") || strings.Index(s, "active command") < 0 || strings.Index(s, "active command") > strings.Index(s, "assignment") {
			t.Fatal(s)
		}
		w.graphKey("space")
		if !strings.Contains(view(), "more context") {
			t.Fatal(view())
		}
		w.graphKey("space")
		r.promptOnly = false
		if !strings.Contains(view(), "more context") {
			t.Fatal("hid actual report")
		}
	}
}
