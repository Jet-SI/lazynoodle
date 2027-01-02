package tui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// The order ID establishes membership. Only scheduler decisions establish merges.
var reviewTarget = regexp.MustCompile("^(?:只读审查提交 |Read-only review of )([a-f0-9]{40}|[a-f0-9]{64})(?:，|[.])")

type replayLine struct {
	record
	step, round string
	review      bool
}

func (x replayLine) label() string {
	if x.step == "" {
		return tr("规划", "Plan")
	}
	s := "#" + x.step + x.round + " "
	if x.review {
		return s + tr("审查", "Review")
	}
	return s + tr("执行", "Work")
}

func (x replayLine) result() string {
	if x.State == "failed" || x.State == "error" || x.State == "killed" || x.State == "cancelled" {
		return ansiState(x.State)
	}
	if x.review {
		if m := reviewTarget.FindStringSubmatch(x.Title); m != nil && len(x.Body) <= 16384 && (x.State == "completed" || x.State == "done") {
			v := parseVerdict(x.Body, m[1])
			if v.Head != "" {
				return v.label() + " " + v.Head[:8]
			}
		}
		return tr("结论未核实", "Verdict unverified")
	}
	return ansiState(x.State)
}

func ansiState(state string) string { return one(stateBadge(state)) }

func replayRows(history []record) map[string]row {
	groups := map[string][]replayLine{}
	for _, r := range history {
		m := teamOrder.FindStringSubmatch(r.Order)
		if m == nil {
			continue
		}
		groups[m[1]] = append(groups[m[1]], replayLine{r, m[2], m[3], m[4] != ""})
	}
	out := map[string]row{}
	for id, lines := range groups {
		hasPlan, hasWork := false, false
		for _, l := range lines {
			if l.step == "" {
				hasPlan = true
			} else if !l.review {
				hasWork = true
			}
		}
		if !hasPlan || !hasWork {
			continue
		}
		sort.SliceStable(lines, func(i, j int) bool {
			a, b := lines[i], lines[j]
			if a.Started.Equal(b.Started) {
				return a.Order < b.Order
			}
			return a.Started.Before(b.Started)
		})
		var body strings.Builder
		body.WriteString(id + "\n\n")
		var titles []string
		seen := map[string]bool{}
		clock := "15:04:05"
		if lines[0].Started.Local().Format("2006-01-02") != lines[len(lines)-1].Started.Local().Format("2006-01-02") {
			clock = "2006-01-02 15:04:05"
		}
		var decisions []string
		for _, l := range lines {
			at := "—"
			if !l.Started.IsZero() {
				at = l.Started.Local().Format(clock)
			}
			elapsed := ""
			if l.Seconds > 0 {
				elapsed = "  " + durationLabel(l.Seconds)
			}
			fmt.Fprintf(&body, "%s  %s  %s  %s%s\n", at, l.label(), one(l.Agent), l.result(), elapsed)
			if l.step != "" && !l.review {
				name := one(l.Title)
				if first, _, ok := strings.Cut(name, "。"); ok && first != "" {
					name = first
				}
				if !seen[l.step] && name != "" {
					seen[l.step] = true
					short := name
					if m := versionedAssignment.FindStringSubmatch(name); m != nil {
						short = m[3]
					}
					titles = append(titles, ansi.Truncate(short, 24, "…"))
				}
				body.WriteString("  " + name + "\n")
				if l.Decision == "merged" || l.Decision == "rejected" {
					decisions = append(decisions, l.label()+" · "+ansiState(l.Decision))
				}
			}
		}
		body.WriteString(tr("\n## 合并与拒绝记录\n", "\n## Merge and rejection records\n"))
		if len(decisions) == 0 {
			decisions = append(decisions, tr("暂无记录", "No recorded decisions"))
		}
		body.WriteString(strings.Join(decisions, "\n"))
		r := entry(record{State: "doc", Title: tr("回放 · ", "Replay · ") + nonEmpty(strings.Join(titles, " / "), id), Started: lines[0].Started, Body: body.String()})
		r.key = "replay:" + id
		out[lines[len(lines)-1].ID] = r
	}
	return out
}
