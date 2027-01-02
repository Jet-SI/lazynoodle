package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func forkBoard(t *testing.T) Workspace {
	w := motionBoard(t, true)
	team := &teamRun{Goal: "枝序 v0.0.5 编辑体验第二轮", Plan: job{ID: "plan", Agent: "codex", Done: true}}
	for i, name := range []string{"编辑操作", "拖放交互", "快捷键"} {
		a, b := "codex", "agy"
		if i == 2 {
			a, b = b, a
		}
		prompt := fmt.Sprintf("%c | %s 执行，%s 复核。枝序 v0.0.5 编辑体验第二轮，%s", 'A'+i, a, b, name)
		team.Steps = append(team.Steps, teamStep{proposal: proposal{Prompt: prompt}, Work: job{ID: name, Agent: a}})
	}
	w.rows = w.dependencyRows(team)
	w.rows[0].Seconds = 24
	for i := 1; i < 4; i++ {
		w.rows[i].State = "running"
		w.rows[i].Seconds = int64(30 + i)
	}
	w.choose(2)
	return w
}
func TestDependencyCardsFork(t *testing.T) {
	w := forkBoard(t)
	_, width, h := w.cols()
	g, ok := w.cardLayout(width, h)
	if !ok || len(g.links) != 3 || g.nodes[0].x != g.nodes[2].x {
		t.Fatal(g)
	}
	lines := w.drawDependencies(width, h)
	view := ansi.Strip(strings.Join(lines, "\n"))
	t.Log("\n" + view)
	for _, s := range []string{"编辑操作", "拖放交互", "快捷键"} {
		if !strings.Contains(ansi.Strip(lines[9]), s) {
			t.Fatal(view)
		}
	}
	if !strings.Contains(view, "┼") || !strings.Contains(view, "执行，agy 复核") || !strings.Contains(view, "24s") {
		t.Fatal(view)
	}
	w.graphPoint(1, g.height+1, 0)
	if w.pos != 2 {
		t.Fatal("clicked details")
	}
	for i, v := range g.nodes {
		w.graphPoint(v.x+g.ox+1, v.y+g.oy+1, 0)
		if w.pos != i {
			t.Fatal(i, w.pos)
		}
	}
	w.graphKey("z")
	if _, ok := w.cardLayout(width, h); ok {
		t.Fatal("compact layout")
	}
	w.graphPoint(0, 2, 0)
	if w.pos != 1 {
		t.Fatal("compact hit testing")
	}
}
func TestDependencyCardsJoinAndPan(t *testing.T) {
	w := forkBoard(t)
	w.rows[3].deps = []int{1}
	w.rows = append(w.rows, row{key: "dep:join", deps: []int{2, 3}, record: record{Title: "Join"}})
	w.choose(4)
	g, ok := w.cardLayout(60, 23)
	if !ok || len(g.links) != 6 || g.nodes[4].depth != 3 || g.oy >= 0 {
		t.Fatal(g)
	}
	for _, e := range g.links {
		for _, c := range g.route(e, 60) {
			for _, v := range g.nodes {
				x, y := c.x-g.ox-v.x, c.y-g.oy-v.y
				if x >= 0 && x < g.cardW && y >= 0 && y < g.cardH {
					t.Fatal("wire through card", e, c, v)
				}
			}
		}
	}
	for _, size := range [][2]int{{40, 26}, {68, 28}, {90, 30}, {140, 35}, {200, 52}} {
		w.width, w.height = size[0], size[1]
		_, width, h := w.cols()
		for i := range w.rows {
			w.choose(i)
			for _, delta := range []int{-1, 1, 1} {
				w.graphPoint(1, 1, delta)
				lines := w.drawDependencies(width, h)
				if len(lines) > h {
					t.Fatal(size, len(lines))
				}
				for _, s := range lines {
					if ansi.StringWidth(s) > width {
						t.Fatal(size, s)
					}
				}
			}
		}
	}
}

func TestDependencyCardsAmbiguousJunction(t *testing.T) {
	w := forkBoard(t)
	// [1,2] -> 3 and 2 -> 4 must not imply 1 -> 4.
	w.rows[3].deps = []int{1, 2}
	w.rows = append(w.rows, row{key: "dep:last", deps: []int{2}, record: record{Title: "Last"}})
	if _, ok := w.cardLayout(80, 32); ok {
		t.Fatal("ambiguous bus")
	}
	if view := ansi.Strip(strings.Join(w.drawDependencies(80, 32), "\n")); !strings.Contains(view, "← 1, 2") || !strings.Contains(view, "← 2") {
		t.Fatal(view)
	}
}

func TestDependencyCardsMotionAndFallback(t *testing.T) {
	w := forkBoard(t)
	for _, size := range [][2]int{{32, 18}, {50, 42}, {100, 30}, {127, 23}, {180, 40}} {
		w.width, w.height = size[0], size[1]
		_, width, h := w.cols()
		_, ok := w.cardLayout(width, h)
		if ok == w.compactTerminal() {
			t.Fatal(size, ok)
		}
		for _, compact := range []bool{false, true} {
			w.graph.compact = compact
			before := w.drawDependencies(width, h)
			if !compact && ok {
				paths := w.dependencyPaths(width, h, []bool{false, false, true, false})
				if len(paths) != 1 || len(paths[0]) != 3 {
					t.Fatal(size, paths)
				}
			}
			for _, line := range before {
				if ansi.StringWidth(line) > width {
					t.Fatal(size, line)
				}
			}
		}
		w.graph.compact = false
	}
}
