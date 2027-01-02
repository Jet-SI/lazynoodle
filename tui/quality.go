package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// The quality view and provider suggestions share execution outcomes.
type qualitySample struct {
	name                                                    string
	sessions, passed, failed, blocked, unrated, mergeErrors int
	merged, changes, rejected                               int
	durations                                               []int64
	tokens                                                  int64
	reported                                                int
}

func (q *qualitySample) add(r record, h archive) {
	q.sessions++
	if r.Seconds > 0 {
		q.durations = append(q.durations, r.Seconds)
	}
	if r.ReportedTokens > 0 {
		q.tokens += r.ReportedTokens
		q.reported++
	}
	outcome := h.events.delivery(r.Order, r.ID, r.Index)
	terminal, ok := h.events.terminal[r.Order]
	match := ok && terminal.session == r.ID
	switch {
	case outcome == mergeFailed:
		q.mergeErrors++
	case outcome == changesRequested:
		q.changes++
	case r.Decision == "rejected" || outcome == deliveryRejected || match && terminal.rejected:
		q.rejected++
	case r.Decision == "merged":
		q.passed++
		q.merged++
	case blockedWriteReport(r):
		q.blocked++
	case match && terminal.failed:
		q.failed++
	case match:
		q.passed++
	case r.State == "failed":
		q.failed++
	case r.State == "done" || r.State == "completed":
		q.passed++
	default:
		q.unrated++
	}
}

// One sample per archived session. The archive is newest first.
func qualitySamples(s Snapshot, limit int) []qualitySample {
	return samplesForRole(s, limit, "")
}
func samplesForRole(s Snapshot, limit int, role string) []qualitySample {
	byAgent := map[string]*qualitySample{}
	seen := map[string]bool{}
	for _, a := range s.Active {
		seen[a.ID] = true
	}
	for _, p := range s.PendingReviews {
		seen[p.SessionID] = true
	}
	for _, r := range s.History.Records {
		name := normalizeProvider(r.Agent)
		if r.ID == "" || seen[r.ID] || name == "" || isActiveStatus(r.State) {
			continue
		}
		seen[r.ID] = true
		if role != "" && archivedRole(r) != role {
			continue
		}
		if byAgent[name] == nil {
			byAgent[name] = &qualitySample{name: name}
		}
		q := byAgent[name]
		if limit <= 0 || q.sessions < limit {
			q.add(r, s.History)
		}
	}
	out := make([]qualitySample, 0, len(byAgent))
	for _, q := range byAgent {
		slices.Sort(q.durations)
		out = append(out, *q)
	}
	slices.SortFunc(out, func(a, b qualitySample) int { return strings.Compare(a.name, b.name) })
	return out
}

func qualityRate(n, total int) string {
	if total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%% (%d/%d)", 100*float64(n)/float64(total), n, total)
}

func (q qualitySample) median() string {
	n := len(q.durations)
	if n == 0 {
		return "—"
	}
	a, b := q.durations[(n-1)/2], q.durations[n/2]
	return durationLabel(a + (b-a)/2)
}

func (q qualitySample) breakdown() string {
	return fmt.Sprintf(tr("失败 %d · 写入受阻 %d · 合并受阻 %d · 拒绝 %d · 未知 %d", "Failed %d · Write blocked %d · Merge errors %d · Rejected %d · Unknown %d"), q.failed, q.blocked, q.mergeErrors, q.rejected, q.unrated)
}

func (w Workspace) qualityLines() []string {
	limit := 20
	if w.dev.allQuality {
		limit = 0
	}
	var lines []string
	add := func(line string) { lines = append(lines, strings.Split(ansi.Hardwrap(line, w.width, true), "\n")...) }
	pair := func(a, b string) {
		if width := max(27, ansi.StringWidth(a)+2); width+ansi.StringWidth(b) <= w.width {
			add(fill(a, width) + b)
		} else {
			add(a)
			add(b)
		}
	}
	if w.err != nil {
		add(errorStyle.Render(tr("刷新失败 · 上次快照", "Refresh failed · Last snapshot")))
	}
	samples := qualitySamples(w.snapshot, limit)
	wide := w.width >= 92
	columns := func(name, count, success, rework, median, tokens string) string {
		return fill(name, 14) + alignCellRight(count, 6, muted) + alignCellRight(success, 18, sectionStyle) + alignCellRight(rework, 18, sectionStyle) + alignCellRight(median, 18, blue) + alignCellRight(tokens, 18, blue)
	}
	if wide && len(samples) > 0 {
		add(columns("Agent", tr("会话", "Runs"), tr("执行成功", "Success"), tr("人工返工", "Rework"), tr("耗时中位", "Median"), "Tokens"))
		add(muted.Render(strings.Repeat("─", 92)))
	}
	for _, q := range samples {
		success := qualityRate(q.passed, q.passed+q.failed+q.blocked)
		rework := qualityRate(q.changes, q.merged+q.changes+q.rejected)
		tok := "—"
		if q.reported > 0 {
			tok = formatUsageTokens(q.tokens, true)
		}
		tokens := fmt.Sprintf("%s (%d/%d)", tok, q.reported, q.sessions)
		median := fmt.Sprintf("%s (%d/%d)", q.median(), len(q.durations), q.sessions)
		if wide {
			add(columns(titleStyle.Render(q.name), fmt.Sprint(q.sessions), success, rework, median, tokens))
		} else {
			add(titleStyle.Render(fmt.Sprintf(tr("%s · %d 次会话", "%s · n=%d"), q.name, q.sessions)))
			pair(tr("执行成功 ", "Success ")+success, tr("人工返工 ", "Rework ")+rework)
			pair(blue.Render(tr("耗时中位 ", "Median ")+median), blue.Render("Tokens "+tokens))
			add(q.breakdown())
			add("")
		}
	}
	if wide && len(samples) > 0 {
		add("")
		add(titleStyle.Render(tr("其他结果", "Other outcomes")))
		for _, q := range samples {
			add(fill(q.name, 15) + q.breakdown())
		}
		add("")
	}
	if len(lines) == 0 {
		add(tr("暂无已归档的会话", "No archived sessions yet"))
	}
	add(muted.Render(tr("执行成功率 = 成功 ÷（成功 + 失败 + 写入受阻）。写入受阻根据报告识别。", "Success = completed / (completed + failed + reported write blocks).")))
	add(muted.Render(tr("人工返工率 = 要求修改 ÷（合并 + 要求修改 + 拒绝）。不含自动复核轮次。", "Rework = manual change requests / (merges + requests + rejections). Excludes automated review rounds.")))
	add(muted.Render(tr("耗时和 Token 总量括号内为上报覆盖。— 表示无数据。", "Time and token totals show reporting coverage. — means no data.")))
	return lines
}

func (w Workspace) qualityScreen() string {
	title := tr("执行质量 · 每人最近 20 次", "Quality · Last 20 per agent")
	if w.dev.allQuality {
		title = tr("执行质量 · 全部历史", "Quality · All sessions")
	}
	n := w.height - 2
	lines := w.qualityLines()
	off := min(w.dev.qualityOffset, max(0, len(lines)-n))
	out := []string{titleStyle.Render(fill(title, w.width))}
	out = append(out, lines[off:min(off+n, len(lines))]...)
	for len(out) < n+1 {
		out = append(out, "")
	}
	help := tr("Tab 趋势  r 范围  ↑↓  Esc 退", "Tab Usage  r Range  ↑↓  Esc")
	if w.width >= 46 {
		help += fmt.Sprintf("  %d/%d", min(off+n, len(lines)), len(lines))
	}
	return strings.Join(append(out, blue.Render(fill(help, w.width))), "\n")
}

func (w *Workspace) scrollQuality(delta int) {
	end := max(0, len(w.qualityLines())-w.height+2)
	w.dev.qualityOffset = max(0, min(end, min(end, w.dev.qualityOffset)+delta))
}
