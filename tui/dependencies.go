package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Keep the scheduler's execution state and the approved dependency list
// separate. Order ownership alone never implies a dependency.
func (w Workspace) currentTeam() *teamRun {
	t := w.team
	if t == nil || t.Phase == proposed {
		t = w.lastTeam
	}
	if t == nil || t.Phase == proposed {
		return nil
	}
	if t.Phase >= finished {
		if len(w.snapshot.Active)+len(w.snapshot.ActiveOrderIDs) > 0 {
			return nil
		}
		// A superseded worktree can remain in both the review and order lists.
		if len(w.snapshot.PendingReviews) > 0 {
			old := make(map[string]bool)
			// Superseded also contains prior teams. Only this team's
			// rounds have nodes in the displayed graph.
			for _, step := range t.Steps {
				for _, round := range step.Rounds {
					old[round.Work.ID] = true
				}
			}
			pending := make(map[string]bool)
			for _, r := range w.snapshot.PendingReviews {
				if r.OrderID == "" || !old[r.OrderID] {
					return nil
				}
				pending[r.OrderID] = true
			}
			for _, o := range w.snapshot.Orders {
				if !pending[o.ID] {
					return nil
				}
			}
			return t
		}
		if len(w.snapshot.Orders) > 0 {
			return nil
		}
		if h := w.snapshot.History.Records; len(h) > 0 && !strings.HasPrefix(h[0].Order, t.Plan.ID) {
			return nil
		}
	}
	return t
}
func (w Workspace) dependencyRows(t *teamRun) []row {
	byOrder := map[string]row{}
	for _, r := range w.snapshot.History.Records {
		if _, ok := byOrder[r.Order]; !ok {
			byOrder[r.Order] = entry(r)
		}
	}
	live := w.snapshot
	live.History.Records = nil
	for _, r := range rowsFor(live, 1) {
		if r.Order != "" {
			byOrder[r.Order] = r
		}
	}
	for _, a := range w.snapshot.Active {
		for _, o := range w.snapshot.Orders {
			for _, st := range o.Stages {
				if a.ID != "" && st.SessionID == a.ID {
					liveRow := entry(record{ID: a.ID, Tree: a.WorktreeName, State: a.Status, Seconds: a.DurationSeconds, Action: visibleAction(a.CurrentAction)})
					if runningState(a.Status) && a.ContextWindowUsagePct > 0 && a.ContextWindowUsagePct <= 1 {
						liveRow.graphData.context = a.ContextWindowUsagePct
					}
					byOrder[o.ID] = liveRow
				}
			}
		}
	}
	for _, r := range rowsFor(w.snapshot, 2) {
		byOrder[r.Order] = r
	}
	var out []row
	add := func(j job, title string, deps []int) {
		x, ok := byOrder[j.ID]
		if !ok {
			x = entry(record{})
		}
		x.prefix = ""
		x.parent = ""
		x.key = "dep:" + j.ID
		x.Order = j.ID
		x.Title = title
		x.Agent = j.Agent
		x.deps = deps
		if x.Body == "" {
			x.Body = j.Prompt
		}
		x.promptOnly = x.Body != "" && x.Body == j.Prompt
		if x.State == "" {
			x.State = "waiting"
			if j.Sent {
				x.State = "queued"
			}
			if j.Done {
				x.State = "done"
			}
		}
		if w.snapshot.History.events.terminal[j.ID].failed {
			x.State = "failed"
		}
		out = append(out, x)
	}
	add(t.Plan, tr("规划 · ", "Plan · ")+one(t.Goal), nil)
	out[0].Body = t.Goal
	out[0].graphData.total = len(t.Steps)
	for _, step := range t.Steps {
		if step.Work.Done && (!step.Review.Sent || step.Review.Done && (!t.Strict || step.Verdict.Result == "pass")) && !w.snapshot.History.events.terminal[step.Work.ID].failed && !w.snapshot.History.events.terminal[step.Work.ID].rejected {
			out[0].graphData.done++
		}
	}
	ends := []int{0}
	labels := stepLabels(t)
	for i, step := range t.Steps {
		deps := []int{}
		for _, n := range step.After {
			deps = append(deps, ends[n])
		}
		if len(deps) == 0 {
			deps = []int{0}
		}
		for n := 0; n <= len(step.Rounds); n++ {
			work, review, v := step.Work, step.Review, step.Verdict
			head := nonEmpty(v.Head, step.Head)
			old := n < len(step.Rounds)
			if old {
				r := step.Rounds[n]
				work, review, v, head = r.Work, r.Review, r.Verdict, r.Verdict.Head
			}
			title := one(step.Prompt)
			if n > 0 {
				title = fmt.Sprintf(tr("返工 %d · %s", "Revision %d · %s"), n, title)
			}
			if old {
				title = fmt.Sprintf(tr("旧稿 %d · %s", "Previous %d · %s"), n+1, title)
			}
			first := len(out)
			add(work, fmt.Sprintf("%d · %s", i+1, title), deps)
			// Later rounds depend on their previous review, not directly on the original writers.
			if n == 0 {
				for _, d := range step.Serialized {
					if d < 1 || d >= len(ends) || !slices.Contains(step.After, d) {
						continue
					}
					if reason := t.writeReason(i+1, d); reason != "" {
						out[first].graphData.conflicts = append(out[first].graphData.conflicts, scopeEdge{ends[d], d, reason})
					}
				}
			}
			if !old && !work.Sent && !work.Done && out[first].State == "waiting" {
				out[first].reason, out[first].graphData.blocker = w.waitTarget(t, step)
			}
			out[first].shortTitle = strings.TrimSuffix(out[first].Title, one(step.Prompt)) + labels[i]
			if old || review.Sent {
				label := tr("审查", "Review")
				if v.Result != "" {
					label = v.label()
				}
				add(review, fmt.Sprintf("%d.%d · %s", i+1, n+1, label), []int{first})
				if v.Result != "" && v.Result != "pass" {
					out[len(out)-1].State = "failed"
				}
			}
			attachReviewEvidence(out[first:], head, v.Summary)
			deps = []int{len(out) - 1}
		}
		ends = append(ends, len(out)-1)
	}
	return out
}

// Both endpoints describe the same commit. Keep the original reports intact.
func attachReviewEvidence(nodes []row, head, summary string) {
	var lines []string
	if head != "" {
		lines = append(lines, tr("提交 ", "Commit ")+one(head))
	}
	if summary != "" {
		lines = append(lines, tr("审查摘要 ", "Review summary ")+one(summary))
	}
	if len(lines) == 0 {
		return
	}
	evidence := strings.Join(lines, "\n")
	for i := range nodes {
		action := nodes[i].Action
		nodes[i].Action = evidence
		if action != "" {
			nodes[i].Action += "\n" + plain(action)
		}
	}
}

func (w Workspace) dependencyGraph() bool {
	return len(w.rows) > 0 && strings.HasPrefix(w.rows[0].key, "dep:")
}
func (w Workspace) depPitch(h int) int {
	if w.graph.compact || h < len(w.rows)*3+4 {
		return 2
	}
	return 3
}
func (w Workspace) depWindow(h int) (int, int) {
	// Use the same viewport for rendering and mouse hit testing.
	space := w.graphBudget(h)
	if h < 10 && !w.zoom {
		space = max(2, h-3)
	}
	size := min(len(w.rows), max(1, space/w.depPitch(h)))
	return min(max(0, w.pos-size/2), len(w.rows)-size), size
}
func (w *Workspace) moveDependency(key string) {
	i := w.pos
	switch key {
	case "up":
		i--
	case "down":
		i++
	case "left":
		if d := w.rows[i].deps; len(d) > 0 {
			i = d[0]
		}
	case "right":
		for n := i + 1; n < len(w.rows); n++ {
			for _, d := range w.rows[n].deps {
				if d == i {
					w.choose(n)
					return
				}
			}
		}
	}
	w.choose(i)
}

// One vertical lane per source, recycled only after its last child.
// Corners mark joins, crossings without a junction remain independent.
func (w Workspace) dependencyLanes() (last, lane []int, rail int) {
	last = make([]int, len(w.rows))
	for i, r := range w.rows {
		for _, d := range r.deps {
			last[d] = i
		}
	}
	lane = make([]int, len(last))
	var until []int
	for i, end := range last {
		if end == 0 {
			continue
		}
		n := 0
		for n < len(until) && until[n] >= i {
			n++
		}
		if n == len(until) {
			until = append(until, 0)
		}
		until[n] = end
		lane[i] = n
	}
	rail = 2*len(until) + 2
	return
}

func (w Workspace) dependencyCells(i, k int, last, lane []int, rail int) []rune {
	r := w.rows[i]
	cells := []rune(strings.Repeat(" ", rail))
	for j, end := range last {
		if j < i && end > i || j < i && end == i && k == 0 {
			cells[2*lane[j]] = '│'
		}
	}
	if k == 0 {
		for _, d := range r.deps {
			c := lane[d] * 2
			for n := c + 1; n < rail; n++ {
				switch cells[n] {
				case '│':
					cells[n] = '╳'
				case ' ':
					cells[n] = '─'
				}
			}
			if last[d] == i {
				cells[c] = '╰'
				for _, other := range r.deps {
					if lane[other] < lane[d] {
						cells[c] = '┴'
					}
				}
			} else {
				cells[c] = '├'
			}
		}
		if len(r.deps) > 0 {
			cells[rail-1] = '▶'
		}
	} else if last[i] > 0 {
		c := lane[i] * 2
		cells[c] = '│'
		if k == 1 {
			cells[c] = '╭'
			for n := c + 1; n < rail; n++ {
				if cells[n] == '│' {
					cells[n] = '╳'
				} else {
					cells[n] = '─'
				}
			}
		}
	}
	return cells
}

func dependencyStatus(r row) string {
	badge := r.badge()
	if r.alert.level == 0 && r.audit.state() == "clean" && r.Decision == "" {
		badge = stateBadge(r.State)
	}
	return badge
}
func dependencyBadge(r row, width, rail int) string {
	badge := dependencyStatus(r)
	if r.alert.level == 0 && width-rail-ansi.StringWidth(badge) < 16 {
		badge = ansi.Truncate(badge, 1, "")
	}
	return badge
}

func (w Workspace) dependencyPaths(width, h int, live []bool) []motionPath {
	if g, ok := w.cardLayout(width, h); ok {
		var paths []motionPath
		for _, e := range g.links {
			if live[e.to] {
				if p := g.route(e, width); len(p) > 0 {
					paths = append(paths, p)
				}
			}
		}
		return paths
	}
	start, count := w.depWindow(h)
	pitch := w.depPitch(h)
	last, lane, rail := w.dependencyLanes()
	var paths []motionPath
	// Shared lanes can occur in several paths. Resolve each visible line only once.
	lines := make([][]rune, min(h, count*pitch))
	for i := start; i < start+count; i++ {
		if !live[i] || len(w.rows[i].deps) == 0 {
			continue
		}
		end := (i - start) * pitch
		if w.compactTerminal() {
			if end < h && width-rail-ansi.StringWidth(dependencyBadge(w.rows[i], width, rail)) > 1 {
				paths = append(paths, motionPath{{rail, end}})
			}
			continue
		}
		for _, d := range w.rows[i].deps {
			var path motionPath
			x := 2 * lane[d]
			begin := (d-start)*pitch + 1
			for y := max(0, begin); y <= end && y < h; y++ {
				row := start + y/pitch
				if row == w.pos {
					continue
				}
				if lines[y] == nil {
					lines[y] = w.dependencyCells(row, y%pitch, last, lane, rail)
				}
				cells := lines[y]
				switch y {
				case begin:
					for k := min(width, rail) - 1; k > x; k-- {
						if cells[k] == '─' {
							path = append(path, motionCell{k, y})
						}
					}
				case end:
					for k := x + 1; k < min(width, rail); k++ {
						if cells[k] == '─' {
							path = append(path, motionCell{k, y})
						}
					}
				default:
					if x < width && cells[x] == '│' {
						path = append(path, motionCell{x, y})
					}
				}
			}
			if len(path) > 0 {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

func (w Workspace) drawDependencies(width, h int) []string {
	if width <= 0 || h <= 0 || len(w.rows) == 0 {
		return nil
	}
	if g, ok := w.cardLayout(width, h); ok {
		return w.drawDependencyCards(g, width, h)
	}
	pitch := w.depPitch(h)
	start, count := w.depWindow(h)
	last, lane, rail := w.dependencyLanes()
	lights := w.motion.lights()
	lines := []string{}
	for i := start; i < start+count; i++ {
		r := w.rows[i]
		for k := 0; k < pitch && len(lines) < h; k++ {
			cells := w.dependencyCells(i, k, last, lane, rail)
			y := len(lines)
			lead := muted.Render(string(cells))
			if i == w.pos {
				lead = successStyle.Render(string(cells))
			} else if len(lights) > 0 && !w.compactTerminal() {
				var b strings.Builder
				from := 0
				for x, c := range cells {
					if lights[motionCell{x, y}] && (c == '─' || c == '│') {
						b.WriteString(muted.Render(string(cells[from:x])))
						b.WriteString(motionLight(string(c)))
						from = x + 1
					}
				}
				if from > 0 {
					b.WriteString(muted.Render(string(cells[from:])))
					lead = b.String()
				}
			}
			text := ""
			if k == 0 {
				badge := dependencyBadge(r, width, rail)
				gap := " "
				if len(r.graphData.conflicts) > 0 {
					gap = warnStyle.Render("!")
				} else if w.compactTerminal() && lights[motionCell{rail, y}] {
					gap = "•"
				}
				title := fill(gap+dependencyLabel(r), width-rail-ansi.StringWidth(badge)-1)
				if i == w.pos {
					title = selectedRow.Render(title)
				}
				text = title + " " + badge
			} else if k == 1 {
				info := r.nodeInfo()
				if r.Seconds > 0 {
					info += " · " + durationLabel(r.Seconds)
				}
				var sources []string
				for _, d := range r.deps {
					if d > 0 {
						sources = append(sources, strings.SplitN(w.rows[d].Title, " · ", 2)[0])
					}
				}
				if len(sources) > 0 {
					info += "  ← " + strings.Join(sources, ", ")
				}
				if why := r.why(); why != "" {
					info = why + " · " + info
				} else if r.Action != "" {
					info += " · " + one(r.Action)
				}
				text = blue.Render(" " + info)
			}
			lines = append(lines, fill(lead+text, width))
		}
	}
	if w.zoom {
		return lines
	}
	for len(lines) < w.depGraphHeight(depLayout{}, false, h) {
		lines = append(lines, "")
	}
	return w.depDetails(lines, width, h)
}

// The separator and title stay fixed while the task text scrolls.
type depPreview struct {
	title     string
	body      []string
	size, off int
}

func (w Workspace) previewText(width, space int) depPreview {
	if space < 3 || width < 1 {
		return depPreview{}
	}
	r := w.rows[w.pos]
	p := depPreview{size: space - 1}
	if r.Action == "" || p.size >= 6 {
		title := dependencyLabel(r)
		if r.Body == "" && r.Action == "" {
			title = one(r.Title)
		}
		p.title = ansi.Truncate(titleStyle.Render(title), width, "…")
		if p.title != "" {
			p.size--
		}
	}
	appendText := func(text string) {
		if text != "" {
			p.body = append(p.body, strings.Split(ansi.Hardwrap(plain(text), width, true), "\n")...)
		}
	}
	if r.Action != "" {
		appendText(r.Action)
		for i, line := range p.body {
			p.body[i] = blue.Render(line)
		}
	}
	if why := r.why(); why != "" {
		if r.reason != "" && r.Agent != "" {
			why = one(r.Agent) + " · " + why
		}
		var note []string
		for _, line := range strings.Split(ansi.Hardwrap(why, width, true), "\n") {
			note = append(note, warnStyle.Render(line))
		}
		p.body = append(note, p.body...)
	}
	for _, edge := range r.graphData.conflicts {
		note := fmt.Sprintf(tr("自动串行 ← #%d · %s", "Auto-serial ← #%d · %s"), edge.step, edge.reason)
		appendText(ansi.Wrap(plain(note), width, ""))
	}
	if metric := r.metric(); metric != "" {
		appendText(metric)
	}
	if before, context, after, ok := w.promptContext(r); ok {
		appendText(before)
		if w.graph.expanded == r.key {
			p.body = append(p.body, muted.Render(tr("▾ 原始需求 · Space 收起", "▾ Request · Space collapse")))
			appendText(context)
		} else {
			p.body = append(p.body, muted.Render(tr("▸ 原始需求 · Space 展开", "▸ Request · Space expand")))
		}
		appendText(after)
	} else {
		appendText(r.Body)
	}
	p.off = min(w.scroll, max(0, len(p.body)-p.size))
	return p
}

func (w Workspace) depDetails(lines []string, width, h int) []string {
	p := w.previewText(width, h-len(lines))
	if p.size == 0 {
		return lines
	}
	label := ""
	if len(p.body) > p.size {
		label = fmt.Sprintf(" %d–%d/%d ", p.off+1, p.off+p.size, len(p.body))
		if ansi.StringWidth(label)+11 <= width {
			label = " PgUp/PgDn " + label
		}
		label = ansi.Truncate(label, width, "")
	}
	grip := ""
	if !w.compactTerminal() && width >= 38 && h >= 13 && width-ansi.StringWidth(label) >= 8 {
		grip = " ↕ "
	}
	rule := width - ansi.StringWidth(label) - ansi.StringWidth(grip)
	lines = append(lines, muted.Render(strings.Repeat("─", rule/2)+grip+strings.Repeat("─", rule-rule/2)+label))
	if p.title != "" {
		lines = append(lines, p.title)
	}
	for _, line := range p.body[p.off:min(len(p.body), p.off+p.size)] {
		lines = append(lines, fill(line, width))
	}
	return lines
}

func (w Workspace) depGraphHeight(g depLayout, cards bool, h int) int {
	if cards {
		return g.height
	}
	if w.graph.split > 0 && !w.compactTerminal() && h >= 13 {
		return w.graphBudget(h)
	}
	_, count := w.depWindow(h)
	return min(h, count*w.depPitch(h))
}

func (w *Workspace) scrollPreview(width, space, dir int, page bool) bool {
	p := w.previewText(width, space)
	if p.size == 0 || len(p.body) <= p.size {
		return false
	}
	step := min(3, p.size)
	if page {
		step = max(1, p.size-1)
	}
	w.scroll = max(0, min(p.off+dir*step, len(p.body)-p.size))
	return true
}

// Fold only the scheduler's exact context block, never a report or the
// instructions following the request (including write restrictions).
func (w Workspace) promptContext(r row) (before, context, after string, ok bool) {
	if !r.promptOnly || len(w.rows) == 0 || w.rows[0].Body == "" {
		return
	}
	goal := w.rows[0].Body
	for _, marker := range []string{"原始需求（仅作上下文）", "Original request (context only)"} {
		if a, b, found := strings.Cut(r.Body, "\n\n"+marker+"\n"+goal+"\n\n"); found {
			return a, goal, b, true
		}
	}
	return
}
