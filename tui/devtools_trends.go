package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type usageDay struct {
	date                                        time.Time
	sessions, tokensKnown, costKnown, timeKnown int
	tokens, seconds                             int64
	usd                                         float64
}

// Attribute each session once, by its archived start date. LastActivity and
// snapshot-wide cost cannot establish when a session started or what it cost.
func usageWeek(s Snapshot, now time.Time) (days [7]usageDay) {
	today := now.Local()
	byDate := map[string]*usageDay{}
	for i := range days {
		days[i].date = today.AddDate(0, 0, i-6)
		byDate[days[i].date.Format(time.DateOnly)] = &days[i]
	}
	for _, u := range usageSessions(s) {
		if u.started.IsZero() {
			continue
		}
		d := byDate[u.started.Local().Format(time.DateOnly)]
		if d == nil {
			continue
		}
		d.sessions++
		if n, ok := u.finalTokens(); ok {
			d.tokens += n
			d.tokensKnown++
		}
		if v, ok := u.finalCost(); ok {
			d.usd += v
			d.costKnown++
		}
		if u.durationSeconds > 0 {
			d.seconds += u.durationSeconds
			d.timeKnown++
		}
	}
	return days
}

func (w Workspace) trendScreen() string {
	now := time.Now()
	if w.now != nil {
		now = w.now()
	}
	width := min(16, (w.width-8)/3)
	costWidth := min(16, w.width-8-width*2)
	row := func(date, tok, cost, dur string) string {
		return fill(date, 5) + " " + alignCellRight(tok, width, blue) + " " + alignCellRight(cost, costWidth, costStyle) + " " + alignCellRight(dur, width, sectionStyle)
	}
	lines := []string{titleStyle.Render(tr("近7天 · Tab 质量  Esc 返回", "7 days · Tab Quality  Esc")),
		row(tr("日期", "Date"), "Tokens", tr("费用$", "USD"), tr("耗时", "Time"))}
	for _, d := range usageWeek(w.snapshot, now) {
		cell := func(n int, value string, number float64, limit int) string {
			if n == 0 {
				return "-"
			}
			suffix := ""
			if n < d.sessions {
				suffix = "*"
			}
			for precision := 2; ansi.StringWidth(value+suffix) > limit && precision > 0; precision-- {
				value = strconv.FormatFloat(number, 'g', precision, 64)
				value = strings.ReplaceAll(value, "e+", "e")
				value = strings.ReplaceAll(value, "e-0", "e-")
			}
			return value + suffix
		}
		tok := formatUsageTokens(d.tokens, true)
		if width >= 12 {
			tok = strconv.FormatInt(d.tokens, 10)
		}
		cost := strings.Replace(formatUsageCost(d.usd, true), "$", "", 1)
		dur := strings.ReplaceAll(durationLabel(d.seconds), " ", "")
		if (len(dur) > width || len(dur) == width && d.timeKnown < d.sessions) && d.seconds >= 3600 {
			dur = fmt.Sprintf("%dh", d.seconds/3600)
		}
		lines = append(lines, row(d.date.Format("01-02"),
			cell(d.tokensKnown, tok, float64(d.tokens), width),
			cell(d.costKnown, cost, d.usd, costWidth),
			cell(d.timeKnown, dur, float64(d.seconds), width)))
	}
	lines = append(lines, muted.Render(tr("- 未知  * 部分上报", "- unknown  * partial")))
	for len(lines) < w.height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
