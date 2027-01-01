package tui

import (
	"fmt"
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
				if st.SessionID == a.ID {
					byOrder[o.ID] = entry(record{ID: a.ID, Tree: a.WorktreeName, State: a.Status, Seconds: a.DurationSeconds, Action: a.CurrentAction})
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
	ends := []int{0}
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
	space := h
	if w.rows[w.pos].Action != "" {
		space -= min(6, h/2)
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
func (w Workspace) drawDependencies(width, h int) []string {
	if width <= 0 || h <= 0 || len(w.rows) == 0 {
		return nil
	}
	pitch := w.depPitch(h)
	start, count := w.depWindow(h)
	last := make([]int, len(w.rows))
	for i, r := range w.rows {
		for _, d := range r.deps {
			last[d] = i
		}
	}
	lane := make([]int, len(last))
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
	rail := 2*len(until) + 2
	lines := []string{}
	for i := start; i < start+count; i++ {
		r := w.rows[i]
		for k := 0; k < pitch && len(lines) < h; k++ {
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
			lead := muted.Render(string(cells))
			if i == w.pos {
				lead = successStyle.Render(string(cells))
			}
			text := ""
			if k == 0 {
				badge := r.badge()
				if r.alert.level == 0 && r.audit.state() == "clean" && r.Decision == "" {
					badge = stateBadge(r.State)
				}
				if r.alert.level == 0 && width-rail-ansi.StringWidth(badge) < 16 {
					badge = ""
				}
				title := fill(" "+r.Title, width-rail-ansi.StringWidth(badge)-1)
				if i == w.pos {
					title = selectedRow.Render(title)
				}
				text = title + " " + badge
			} else if k == 1 {
				info := r.Agent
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
				text = blue.Render(" " + info)
			}
			lines = append(lines, fill(lead+text, width))
		}
	}
	if h-len(lines) >= 3 {
		r := w.rows[w.pos]
		lines = append(lines, muted.Render(strings.Repeat("─", width)))
		title := titleStyle.Render(one(r.Title))
		if r.Action != "" && h-len(lines) < 6 {
			title = ""
		}
		for _, text := range []string{ansi.Truncate(title, width, "…"), plain(r.Action), plain(r.Body)} {
			if text == "" {
				continue
			}
			for _, line := range strings.Split(ansi.Hardwrap(text, width, true), "\n") {
				if len(lines) >= h {
					return lines
				}
				lines = append(lines, fill(line, width))
			}
		}
	}
	return lines
}
