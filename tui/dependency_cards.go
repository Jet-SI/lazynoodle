package tui

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Strip only an explicit routing preamble. Reports keep the complete prompt.
var routingPrefix = regexp.MustCompile(`(?i)^([^|｜]{1,32})[|｜]\s*[a-z0-9_.-]+\s*执行[，,]\s*[a-z0-9_.-]+\s*复核[。.]\s*(.+)$`)

func dependencyLabel(r row) string {
	if r.shortTitle != "" {
		return r.shortTitle
	}
	return one(r.Title)
}

// A shared project/version header often consumes the entire visible title.
var versionedAssignment = regexp.MustCompile(`^(.{1,60} v?[0-9]+[.][0-9]+(?:[.][0-9]+)? )([A-F])(?:[ ·:：|｜]+)(.+)$`)

func shortAssignments(t *teamRun) []string {
	if len(t.Steps) < 2 {
		return nil
	}
	labels := make([]string, len(t.Steps))
	var prefix string
	for i, step := range t.Steps {
		parts := versionedAssignment.FindStringSubmatch(one(step.Prompt))
		if parts == nil || i > 0 && parts[1] != prefix || parts[2] != string(rune('A'+i)) {
			return nil
		}
		prefix = parts[1]
		labels[i] = parts[2] + " · " + parts[3]
	}
	return labels
}

// Use only complete, shared introductory clauses, never a guessed summary.
func stepLabels(t *teamRun) []string {
	if labels := shortAssignments(t); labels != nil {
		return labels
	}
	labels := make([]string, len(t.Steps))
	var common string
	for i, s := range t.Steps {
		text := one(s.Prompt)
		labels[i] = text
		parts := routingPrefix.FindStringSubmatch(text)
		if parts == nil {
			common = ""
			continue
		}
		if i == 0 {
			common = parts[2]
		}
		for common != "" && !strings.HasPrefix(parts[2], common) {
			common = common[:len(common)-1]
		}
	}
	if end := strings.LastIndexAny(common, "。；，：:;"); end >= 0 && len(labels) > 1 {
		common = strings.TrimSpace(common[:end])
	} else {
		common = ""
	}
	for i, label := range labels {
		if p := routingPrefix.FindStringSubmatch(label); p != nil {
			task := strings.TrimLeft(strings.TrimPrefix(p[2], common), "。；，：:; ")
			if task == "" {
				task = p[2]
			}
			labels[i] = strings.TrimSpace(p[1]) + " · " + task
		}
	}
	return labels
}

type depLink struct {
	from, to  int
	x1, x2, y int // center columns and first row of the gap, before panning
}
type depLayout struct {
	network
	links       []depLink
	height, gap int
}

// Keep enough space for the divider and readable task text.
func (w Workspace) graphBudget(h int) int {
	if w.zoom {
		return h
	}
	if w.graph.split > 0 {
		return min(h-4, max(5, (h*w.graph.split+50)/100))
	}
	return h - min(6, max(4, h-13))
}

// Rows arrive in topological order. Reserve a slot on intermediate
// levels for long edges so a delayed join never runs through a card.
func (w Workspace) cardLayout(width, h int) (depLayout, bool) {
	if w.compactTerminal() || w.graph.compact || width < 38 || h < 13 || len(w.rows) < 2 {
		return depLayout{}, false
	}
	g := depLayout{gap: 3, network: network{nodes: make([]vertex, len(w.rows)), cardH: 5}}
	if h < 17 && !w.zoom {
		g.gap = 1
		g.cardH = 4
	}
	levels := [][]int{}
	for i, r := range w.rows {
		v := &g.nodes[i]
		for _, d := range r.deps {
			if d < 0 || d >= i {
				return depLayout{}, false
			}
			v.depth = max(v.depth, g.nodes[d].depth+1)
			g.nodes[d].children = append(g.nodes[d].children, i)
		}
		if v.depth == len(levels) {
			levels = append(levels, nil)
		}
		levels[v.depth] = append(levels[v.depth], i)
	}
	type hop struct{ from, to, level, slot int }
	var hops []hop
	for i, r := range w.rows {
		for _, d := range r.deps {
			for l := g.nodes[d].depth + 1; l < g.nodes[i].depth; l++ {
				hops = append(hops, hop{d, i, l, len(levels[l])})
				levels[l] = append(levels[l], -1)
			}
		}
	}
	cols := 1
	for _, level := range levels {
		cols = max(cols, len(level))
	}
	const gap = 2
	g.cardW = min(32, max(17, (width+gap)/cols-gap))
	pitch := g.cardW + gap
	g.span = cols*pitch - gap
	g.high = len(levels)*(g.cardH+g.gap) - g.gap
	g.height = w.graphBudget(h)
	if w.graph.split == 0 || w.zoom {
		g.height = min(g.high, g.height)
	}
	center := func(l, s int) int { return (g.span-(len(levels[l])*pitch-gap))/2 + s*pitch + g.cardW/2 }
	for l, level := range levels {
		for s, i := range level {
			if i >= 0 {
				g.nodes[i].x = center(l, s) - g.cardW/2
				g.nodes[i].y = l * (g.cardH + g.gap)
			}
		}
	}
	// Only combine buses for a real fan-out or fan-in. For ambiguous
	// crossings use the explicit lane renderer with source numbers.
	add := func(a, b, x, y, z int) bool {
		for _, p := range g.links {
			if p.y != z || max(x, y) < min(p.x1, p.x2) || min(x, y) > max(p.x1, p.x2) {
				continue
			}
			if p.x1 != x && p.x2 != y {
				return false
			}
		}
		g.links = append(g.links, depLink{a, b, x, y, z})
		return true
	}
	n := 0
	for i, r := range w.rows {
		for _, d := range r.deps {
			x, z := g.nodes[d].x+g.cardW/2, g.nodes[d].y+g.cardH
			for n < len(hops) && hops[n].from == d && hops[n].to == i {
				p := hops[n]
				n++
				mid := center(p.level, p.slot)
				if !add(d, i, x, mid, z) {
					return depLayout{}, false
				}
				x, z = mid, z+g.gap+g.cardH
			}
			if !add(d, i, x, g.nodes[i].x+g.cardW/2, z) {
				return depLayout{}, false
			}
		}
	}
	// A fork followed by a join on the same horizontal line would
	// visually connect every parent to every child, even for missing edges.
	for _, link := range g.links {
		fork, join := false, false
		for _, other := range g.links {
			if other.y != link.y {
				continue
			}
			fork = fork || other.x1 == link.x1 && other.x2 != link.x2
			join = join || other.x2 == link.x2 && other.x1 != link.x1
		}
		if fork && join {
			return depLayout{}, false
		}
	}
	g.network.center(w, width, g.height)
	return g, true
}

// A route includes the vertical continuation through an empty level.
func (g depLayout) route(e depLink, width int) motionPath {
	var path motionPath
	put := func(x, y int) {
		x += g.ox
		y += g.oy
		if x >= 0 && x < width && y >= 0 && y < g.height {
			path = append(path, motionCell{x, y})
		}
	}
	if g.gap > 1 {
		put(e.x1, e.y)
	}
	step := 1
	if e.x2 < e.x1 {
		step = -1
	}
	for x := e.x1; ; x += step {
		put(x, e.y+g.gap/2)
		if x == e.x2 {
			break
		}
	}
	end := e.y + g.gap
	if end < g.nodes[e.to].y {
		end += g.cardH
	}
	for y := e.y + g.gap/2 + 1; y < end; y++ {
		put(e.x2, y)
	}
	return path
}

func (w Workspace) drawDependencyCards(g depLayout, width, h int) []string {
	canvas := newGraphCanvas(width, g.height)
	lights := w.motion.lights()
	const (
		up    = 1
		down  = 2
		left  = 4
		right = 8
	)
	glyph := []rune(" │││─╯╮┤─╰╭├─┴┬┼")
	wires := map[motionCell]int{}
	styles := map[motionCell]int{}
	conflictOnly := map[motionCell]bool{}
	for _, e := range g.links {
		style := 0
		if runningState(w.rows[e.to].State) {
			style = 1
		}
		if e.from == w.pos || e.to == w.pos {
			style = 2
		}
		conflict := false
		for _, edge := range w.rows[e.to].graphData.conflicts {
			if edge.source == e.from {
				conflict = true
				break
			}
		}
		for _, c := range g.route(e, width) {
			mask := up | down
			if c.y == e.y+g.gap/2+g.oy {
				x := c.x - g.ox
				mask = 0
				if x == e.x1 {
					mask |= up
				}
				if x == e.x2 {
					mask |= down
				}
				if x > min(e.x1, e.x2) {
					mask |= left
				}
				if x < max(e.x1, e.x2) {
					mask |= right
				}
			}
			// Shared wires also carry explicit dependencies. Only highlight
			// segments used exclusively by automatic serialization edges.
			if wires[c] == 0 {
				conflictOnly[c] = conflict
			} else if !conflict {
				conflictOnly[c] = false
			}
			wires[c] |= mask
			styles[c] = max(styles[c], style)
		}
	}
	for c, m := range wires {
		color := muted
		switch styles[c] {
		case 1:
			color = blue
		case 2:
			color = successStyle
		}
		if conflictOnly[c] {
			color = warnStyle
		}
		if lights[c] {
			color = color.Bold(true).Reverse(true)
		}
		canvas[c.y][c.x] = color.Render(string(glyph[m]))
	}
	for i, v := range g.nodes {
		if v.y+g.oy >= g.height || v.y+g.oy+g.cardH <= 0 || v.x+g.ox >= width || v.x+g.ox+g.cardW <= 0 {
			continue
		}
		r := w.rows[i]
		title := dependencyLabel(r)
		// Keep numeric IDs consistent with the rail and dependency references.
		if id, rest, ok := strings.Cut(title, " · "); ok {
			if i == 0 && (id == "规划" || id == "Plan") {
				title = id
			} else if n, err := strconv.Atoi(id); err == nil && n >= 1 && n <= 26 && r.shortTitle != "" && r.Title != r.shortTitle {
				title = id + " · " + strings.TrimPrefix(rest, string(rune('A'+n-1))+" · ")
			}
		}
		if len(r.graphData.conflicts) > 0 {
			title = "! " + title
		}
		label := fill(title, g.cardW-4)
		if i == w.pos {
			label = selectedRow.Render(label)
		}
		info := r.nodeInfo()
		badge := dependencyStatus(r)
		if r.Seconds > 0 {
			elapsed := durationLabel(r.Seconds)
			available := g.cardW - 4 - ansi.StringWidth(badge)
			if available <= len(elapsed) {
				elapsed, _, _ = strings.Cut(elapsed, " ")
			}
			if gap := available - len(elapsed); gap > 0 {
				badge += strings.Repeat(" ", gap) + elapsed
			} else {
				info = elapsed + " " + info
			}
		}
		if why := r.why(); why != "" {
			info = why
		} else if r.Action != "" {
			info += " · " + one(r.Action)
		}
		body := []string{" " + label, " " + badge, " " + muted.Render(info)}
		if g.cardH == 4 {
			if why := r.why(); why != "" && r.alert.level == 0 {
				body[1] = " " + warnStyle.Render(fill(why, g.cardW-4))
			} else if ansi.StringWidth(body[1])+ansi.StringWidth(r.Agent)+1 <= g.cardW-2 {
				body[1] += " " + muted.Render(one(r.Agent))
			}
		}
		card := alertFrame("", "", body, g.cardW, g.cardH, i == w.pos, r.alert.level)
		connectCard(card, g.cardW, len(r.deps) > 0, len(v.children) > 0)
		paintCard(canvas, v.x+g.ox, v.y+g.oy, card, g.cardW)
	}
	lines := make([]string, len(canvas))
	for i, c := range canvas {
		lines[i] = strings.Join(c, "")
	}
	if w.zoom {
		return lines
	}
	return w.depDetails(lines, width, h)
}

// Vertical movement follows actual edges. Among several destinations,
// prefer the closest level and then the closest column.
func (w *Workspace) moveCard(g depLayout, key string) {
	v := g.nodes[w.pos]
	best := w.pos
	dy, dx := g.high+1, g.span+1
	for i, n := range g.nodes {
		switch key {
		case "up":
			if !slices.Contains(w.rows[w.pos].deps, i) {
				continue
			}
		case "down":
			if !slices.Contains(v.children, i) {
				continue
			}
		case "shift+left":
			if n.y != v.y || n.x >= v.x {
				continue
			}
		case "shift+right":
			if n.y != v.y || n.x <= v.x {
				continue
			}
		}
		y, x := max(n.y-v.y, v.y-n.y), max(n.x-v.x, v.x-n.x)
		if y < dy || y == dy && x < dx {
			best, dy, dx = i, y, x
		}
	}
	if best != w.pos {
		w.choose(best)
	}
}
