package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type graphState struct {
	split                int
	dragging             bool
	expanded             string
	folded               map[string]bool
	compact, withHistory bool
	dx, dy               int
}
type vertex struct {
	parent, depth, x, y int
	children            []int
}
type network struct {
	nodes                            []vertex
	cardW, cardH, span, high, ox, oy int
}

func (w Workspace) workflow() bool { return w.page == 1 && w.tabs[1] == 0 }
func (w Workspace) graphOpen() bool {
	return w.workflow() && !w.focus && !w.logs && w.patch == "" && w.query[1] == "" && !w.searching
}
func (w Workspace) network(width, height int) network {
	g := network{nodes: make([]vertex, len(w.rows)), cardH: 5}
	if len(g.nodes) == 0 {
		return g
	}
	index := map[string]int{}
	for i, r := range w.rows {
		v := &g.nodes[i]
		v.parent = -1
		if j, ok := index[r.parent]; ok {
			v.parent = j
			v.depth = g.nodes[j].depth + 1
			g.nodes[j].children = append(g.nodes[j].children, i)
		}
		index[r.key] = i
	}
	const gap = 1
	leaves, levels := 0, 0
	for _, v := range g.nodes {
		levels = max(levels, v.depth+1)
		if len(v.children) == 0 {
			leaves++
		}
	}
	// Keep detail rows whenever all levels fit. Narrow cards use the
	// available columns before resorting to horizontal scrolling.
	maxW := 48
	if w.graph.compact || levels*(g.cardH+gap)-gap > height {
		g.cardH = 4
		if w.graph.compact {
			maxW = 24
		}
	}
	g.cardW = min(maxW, max(12, (width+gap)/leaves-gap))
	pitch := g.cardW + gap
	g.span = leaves*pitch - gap
	col := 0
	for i := range g.nodes {
		v := &g.nodes[i]
		if len(v.children) == 0 {
			v.x = col * pitch
			col++
		}
		v.y = v.depth * (g.cardH + gap)
		g.high = max(g.high, v.y+g.cardH)
	}
	for i := len(g.nodes) - 1; i >= 0; i-- {
		v := &g.nodes[i]
		kids := v.children
		if len(kids) > 0 {
			v.x = (g.nodes[kids[0]].x + g.nodes[kids[len(kids)-1]].x) / 2
		}
	}
	g.center(w, width, height)
	return g
}
func (g *network) center(w Workspace, width, height int) {
	selected := g.nodes[w.pos]
	g.ox = (width - g.span) / 2
	g.oy = 0
	if g.span > width {
		g.ox = -min(g.span-width, max(0, selected.x+g.cardW/2-width/2+w.graph.dx))
	}
	if g.high > height {
		g.oy = -min(g.high-height, max(0, selected.y+g.cardH/2-height/2+w.graph.dy))
	}
}
func (w *Workspace) graphMove(key string) {
	if w.dependencyGraph() {
		w.moveDependency(key)
		return
	}
	_, width, height := w.cols()
	g := w.network(width, height)
	if len(g.nodes) == 0 {
		return
	}
	v := g.nodes[w.pos]
	pos := w.pos
	switch key {
	case "up":
		if v.parent >= 0 {
			pos = v.parent
		}
	case "down":
		if len(v.children) > 0 {
			pos = v.children[0]
		}
	case "left", "right":
		d := 1
		if key == "left" {
			d = -1
		}
		for i := pos + d; i >= 0 && i < len(g.nodes); i += d {
			if g.nodes[i].depth == v.depth {
				pos = i
				break
			}
		}
	}
	w.graph.dx = 0
	w.graph.dy = 0
	w.choose(pos)
}
func (w *Workspace) graphPoint(x, y, delta int) {
	w.graphPointer(x, y, delta, false)
}
func (w *Workspace) graphPointer(x, y, delta int, horizontal bool) {
	if w.portrait() {
		_, _, h := w.cols()
		start, n, pitch := w.phoneWindow(h)
		if delta != 0 {
			w.choose(w.pos + delta)
		} else if y >= 0 && y < n*pitch {
			w.choose(start + y/pitch)
		}
		return
	}
	_, width, height := w.cols()
	var g network
	if w.dependencyGraph() {
		layout, ok := w.cardLayout(width, height)
		top := w.depGraphHeight(layout, ok, height)
		if !w.zoom && y >= top && height-top >= 3 {
			if delta != 0 && !horizontal {
				w.scrollPreview(width, height-top, delta, false)
			}
			return
		}
		if !ok {
			if horizontal {
				return
			}
			start, n := w.depWindow(height)
			if delta != 0 {
				w.choose(w.pos + delta)
			} else if y >= 0 && y < n*w.depPitch(height) {
				w.choose(start + y/w.depPitch(height))
			}
			return
		}
		g, height = layout.network, layout.height
		if y >= height {
			return
		}
	} else {
		g = w.network(width, height)
	}
	if len(g.nodes) == 0 {
		return
	}
	if delta != 0 {
		v := g.nodes[w.pos]
		if g.span > width && (horizontal || g.high <= height || !w.dependencyGraph()) {
			base := v.x + g.cardW/2 - width/2
			w.graph.dx = max(0, min(g.span-width, -g.ox+delta*max(4, g.cardW/2))) - base
		} else if g.high > height && !horizontal {
			base := v.y + g.cardH/2 - height/2
			w.graph.dy = max(0, min(g.high-height, -g.oy+delta*3)) - base
		}
		return
	}
	for i, v := range g.nodes {
		a, b := x-v.x-g.ox, y-v.y-g.oy
		if a >= 0 && a < g.cardW && b >= 0 && b < g.cardH {
			w.choose(i)
			return
		}
	}
}
func (w Workspace) graphCard(i int, g network) []string {
	r := w.rows[i]
	v := g.nodes[i]
	title, detail := one(r.Title), one(r.Agent)
	if v.depth == 0 {
		past := 0
		for _, j := range v.children {
			if strings.HasPrefix(w.rows[j].key, "past:") {
				past++
			}
		}
		detail = fmt.Sprintf(tr("%d 当前 · %d 历史", "Current: %d · Past: %d"), len(v.children)-past, past)
	}
	if v.depth == 1 {
		detail = fmt.Sprintf(tr("%d 个阶段", "Stages: %d"), len(v.children))
		if strings.HasPrefix(r.key, "past:") {
			detail = tr("历史 · ", "Past · ") + detail
		}
	}
	if v.depth == 2 {
		title = nonEmpty(one(r.Agent), one(r.Step))
		detail = one(r.Step)
		if action := one(r.Action); action != "" && isActiveStatus(r.State) {
			detail = action
			if r.Seconds > 0 {
				detail = durationLabel(r.Seconds) + " · " + action
			}
		} else if r.Seconds > 0 {
			detail += " · " + durationLabel(r.Seconds)
		}
		if g.cardH == 4 && r.Step != "" && r.Agent != "" {
			title += " " + one(r.Step)
		}
	}
	label := fill(title, g.cardW-2)
	if i == w.pos {
		label = selectedRow.Render(label)
	}
	body := []string{label, r.badge()}
	if g.cardH == 5 {
		body = append(body, muted.Render(fill(detail, g.cardW-2)))
	}
	card := alertFrame("", "", body, g.cardW, g.cardH, i == w.pos, r.alert.level)
	connectCard(card, g.cardW, v.parent >= 0, len(v.children) > 0)
	return card
}
func connectCard(card []string, width int, incoming, outgoing bool) {
	if incoming {
		card[0] = strings.Replace(card[0], strings.Repeat("─", width-2), strings.Repeat("─", width/2-1)+"┴"+strings.Repeat("─", width-width/2-2), 1)
	}
	if outgoing {
		card[len(card)-1] = strings.Replace(card[len(card)-1], strings.Repeat("─", width-2), strings.Repeat("─", width/2-1)+"┬"+strings.Repeat("─", width-width/2-2), 1)
	}
}

// The one-row gap is also the fork. Leave every branch junction intact,
// including siblings crossed on the way to a more distant running child.
func (w Workspace) graphPaths(width, h int, live []bool) []motionPath {
	g := w.network(width, h)
	var paths []motionPath
	for _, v := range g.nodes {
		y := g.oy + v.y + g.cardH
		if y < 0 || y >= h || len(v.children) == 0 {
			continue
		}
		mid := g.ox + v.x + g.cardW/2
		junction := map[int]bool{}
		for _, j := range v.children {
			junction[g.ox+g.nodes[j].x+g.cardW/2] = true
		}
		for _, j := range v.children {
			if !live[j] {
				continue
			}
			x := g.ox + g.nodes[j].x + g.cardW/2
			var path motionPath
			if len(v.children) == 1 && x >= 0 && x < width {
				path = append(path, motionCell{x, y})
			}
			for k := max(0, min(mid, x)+1); k < min(width, max(mid, x)); k++ {
				if !junction[k] {
					path = append(path, motionCell{k, y})
				}
			}
			if x < mid {
				slices.Reverse(path)
			}
			if len(path) > 0 {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

func (w Workspace) drawGraph(width, height int) []string {
	if w.portrait() {
		return w.phoneGraph(width, height)
	}
	if w.dependencyGraph() {
		return w.drawDependencies(width, height)
	}
	if len(w.rows) == 0 {
		return []string{tr("正在连接调度器…", "Connecting to scheduler…")}
	}
	g := w.network(width, height)
	canvas := newGraphCanvas(width, height)
	put := func(x, y int, c string) {
		if y >= 0 && y < height && x >= 0 && x < width {
			canvas[y][x] = c
		}
	}
	for i, v := range g.nodes {
		if len(v.children) == 0 {
			continue
		}
		mid := g.ox + v.x + g.cardW/2
		fork := g.oy + v.y + g.cardH
		if fork < 0 || fork >= height {
			continue
		}
		first, last := v.children[0], v.children[len(v.children)-1]
		left, right := g.ox+g.nodes[first].x+g.cardW/2, g.ox+g.nodes[last].x+g.cardW/2
		for x := max(0, left); x <= min(width-1, right); x++ {
			put(x, fork, muted.Render("─"))
		}
		put(mid, fork, muted.Render("┴"))
		for _, j := range v.children {
			x := g.ox + g.nodes[j].x + g.cardW/2
			if x < 0 || x >= width {
				continue
			}
			ch := "┬"
			switch {
			case left == right:
				ch = "│"
			case x == left:
				ch = "╭"
			case x == right:
				ch = "╮"
			case x == mid:
				ch = "┼"
			}
			color := muted
			active := isActiveStatus(w.rows[j].State) || w.rows[j].State == "active"
			if active {
				color = blue
				for k := max(0, min(mid, x)+1); k < min(width, max(mid, x)); k++ {
					if canvas[fork][k] == muted.Render("─") {
						put(k, fork, blue.Render("─"))
					}
				}
			} else if j == w.pos || i == w.pos {
				color = successStyle
			}
			put(x, fork, color.Render(ch))
		}
	}
	for cell := range w.motion.lights() {
		if cell.y >= height || cell.x >= width {
			continue
		}
		wire := ansi.Strip(canvas[cell.y][cell.x])
		if wire == "─" || wire == "│" {
			put(cell.x, cell.y, motionLight(wire))
		}
	}
	for i, v := range g.nodes {
		x, y := v.x+g.ox, v.y+g.oy
		if x >= width || x+g.cardW <= 0 || y >= height || y+g.cardH <= 0 {
			continue
		}
		paintCard(canvas, x, y, w.graphCard(i, g), g.cardW)
	}
	if height-g.oy-g.high >= 3 {
		r := w.rows[w.pos]
		start := g.oy + g.high
		canvas[start][0] = muted.Render(strings.Repeat("─", width))
		canvas[start] = canvas[start][:1]
		info := one(r.Title)
		if r.parent != "" && r.parent != "root" {
			info = one(w.rows[g.nodes[w.pos].parent].Title) + " · " + info
		}
		canvas[start+1] = []string{titleStyle.Render(fill(info, width))}
		body := nonEmpty(r.Action, r.Body)
		if r.ID == "root" {
			if w.freshBoard() {
				body = shortcutHints(tr("n 新建任务 · F1 快速入门\n提交前核对执行者和任务范围。", "n New task · F1 Quick start\nCheck provider and scope before submitting."))
			} else if len(w.rows) > 1 && len(w.snapshot.Orders) == 0 && !w.graph.withHistory {
				last := w.rows[len(w.rows)-1]
				body = last.Body
				canvas[start+1] = []string{titleStyle.Render(fill(w.rows[1].Title, width))}
			} else {
				body = tr("↑↓ 选择 · →/Enter 阅读报告 · t 切换历史", "↑↓ Select · →/Enter Read report · t Toggle history")
			}
		}
		text := strings.Split(ansi.Hardwrap(plain(body), width, false), "\n")
		for j := 0; j < min(len(text), height-start-2, 6); j++ {
			canvas[start+2+j] = []string{fill(text[j], width)}
		}
	}
	lines := make([]string, height)
	for i, r := range canvas {
		lines[i] = strings.Join(r, "")
	}
	return lines
}

func (w *Workspace) graphKey(key string) bool {
	if key == "B" && w.dependencyGraph() && w.pos >= 0 && w.pos < len(w.rows) {
		if target := w.rows[w.pos].graphData.blocker; target != "" {
			for i := 0; i < w.pos; i++ {
				if w.rows[i].Order == target {
					w.choose(i)
					break
				}
			}
		}
		return true
	}
	if key == "i" {
		w.openNodeControl()
		return true
	}
	if key == "a" {
		w.showActivity = true
		w.timelineOpen, w.executionOpen = false, false
		w.activityOffset = 0
		return true
	}
	if w.dependencyGraph() && (key == "up" || key == "down" || key == "shift+left" || key == "shift+right") {
		_, width, h := w.cols()
		if g, ok := w.cardLayout(width, h); ok {
			w.moveCard(g, key)
			return true
		}
	}
	switch key {
	case "pgup", "pgdown":
		if !w.dependencyGraph() {
			return false
		}
		_, width, h := w.cols()
		layout, cards := w.cardLayout(width, h)
		dir := 1
		if key == "pgup" {
			dir = -1
		}
		if !w.zoom {
			w.scrollPreview(width, h-w.depGraphHeight(layout, cards, h), dir, true)
		}
		return true
	case "up", "down":
		if w.portrait() {
			return false
		}
		w.graphMove(key)
	case "shift+left", "shift+right":
		w.graphMove(strings.TrimPrefix(key, "shift+"))
	case "left", "esc":
		w.zoom = false
	case "space", " ":
		if w.dependencyGraph() {
			r := w.rows[w.pos]
			if _, _, _, ok := w.promptContext(r); ok {
				if w.graph.expanded == r.key {
					w.graph.expanded = ""
				} else {
					w.graph.expanded = r.key
				}
				w.scroll = 0
			}
			return true
		}
		if len(w.rows) > 0 {
			k := w.rows[w.pos].key
			if w.graph.folded == nil {
				w.graph.folded = map[string]bool{}
			}
			w.graph.folded[k] = !w.graph.folded[k]
			w.rebuild()
		}
	case "t":
		w.graph.withHistory = !w.graph.withHistory
		w.rebuild()
	case "z":
		w.graph.compact = !w.graph.compact
	case "+", "=":
		w.zoom = !w.zoom
	default:
		return false
	}
	w.graph.dx = 0
	w.graph.dy = 0
	return true
}

func (w Workspace) freshBoard() bool {
	s := w.snapshot
	return w.err == nil && len(w.rows) == 1 && w.rows[0].ID == "root" && len(s.Active)+len(s.Orders)+len(s.PendingReviews)+len(s.History.Records)+len(s.Recent) == 0
}

func newGraphCanvas(width, height int) [][]string {
	canvas := make([][]string, height)
	for y := range canvas {
		canvas[y] = make([]string, width)
		for x := range canvas[y] {
			canvas[y][x] = " "
		}
	}
	return canvas
}
func paintCard(canvas [][]string, x, y int, card []string, cardW int) {
	height, width := len(canvas), len(canvas[0])
	for k, line := range card {
		if y+k < 0 || y+k >= height {
			continue
		}
		a, b := max(0, x), min(width, x+cardW)
		if x < 0 {
			line = ansi.TruncateLeft(line, -x, "")
			line = strings.Repeat(" ", max(0, cardW+x-ansi.StringWidth(line))) + line
		}
		canvas[y+k][a] = fill(line, b-a)
		for z := a + 1; z < b; z++ {
			canvas[y+k][z] = ""
		}
	}
}
