package tui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/ofstats"
)

// Resources are explicitly supplied offline exports. No login, routing or account switching.
type resourceBook struct {
	entries     []resourceEntry
	pos, scroll int
}
type resourceEntry struct {
	history map[string]quotaSeries
	account ofstats.Account
	usage   ofstats.Usage
}

func (h *ProjectHub) ImportResources(accounts, usage string) error {
	book := &resourceBook{}
	var quotaTime, usageTime time.Time
	index := map[string]int{}
	if accounts != "" {
		data, modified, err := LoadSnapshotFile(accounts)
		quotaTime = modified
		if err != nil {
			return err
		}
		all, err := ofstats.ParseQuota(data)
		if err != nil {
			return fmt.Errorf("accounts: %w", err)
		}
		for _, a := range all {
			index[a.Name] = len(book.entries)
			book.entries = append(book.entries, resourceEntry{account: a})
		}
	}
	if usage != "" {
		data, modified, err := LoadSnapshotFile(usage)
		usageTime = modified
		if err != nil {
			return err
		}
		all, err := ofstats.ParseUsage(data)
		if err != nil {
			return fmt.Errorf("usage: %w", err)
		}
		for _, u := range all {
			i, ok := index[u.Name]
			if !ok {
				i = len(book.entries)
				book.entries = append(book.entries, resourceEntry{account: ofstats.Account{Name: u.Name}})
			}
			book.entries[i].usage = u
		}
	}
	h.imports.accounts, h.imports.usage = accounts, usage
	h.imports.quotaTime, h.imports.usageTime = quotaTime, usageTime
	book.observe(nil, quotaTime, time.Now())
	h.quota.stop()
	h.resources = book
	h.tab = 4
	return nil
}

// Preserve snapshot indices for refresh and route editing. Display groups in
// first-seen order, with keyboard traversal matching the visible order.
func (b *resourceBook) grouped() []int {
	var agents []string
	groups := map[string][]int{}
	for i, e := range b.entries {
		key := strings.ToLower(one(e.account.Agent))
		if groups[key] == nil {
			agents = append(agents, key)
		}
		groups[key] = append(groups[key], i)
	}
	var order []int
	for _, agent := range agents {
		order = append(order, groups[agent]...)
	}
	return order
}

func (h *ProjectHub) resourceHeight() int {
	n := h.height - 3
	if !h.split() {
		n -= min(len(h.resources.entries), max(2, n/3))
	}
	return n
}

func (h *ProjectHub) resourceKey(key string) {
	b := h.resources
	if len(b.entries) == 0 {
		return
	}
	switch key {
	case "right", "l", "left", "h":
		order := b.grouped()
		step := 1
		if key == "left" || key == "h" {
			step = -1
		}
		b.pos = order[(slices.Index(order, b.pos)+step+len(order))%len(order)]
		b.scroll = 0
		return
	case "down", "j":
		b.scroll++
	case "up", "k":
		b.scroll--
	case "home", "g":
		b.scroll = 0
	case "end", "G":
		b.scroll = math.MaxInt
	default:
		return
	}
	h.clampResourceScroll()
}

func (h *ProjectHub) clampResourceScroll() {
	b := h.resources
	b.scroll = max(0, min(b.scroll, len(h.resourceDetails(nil))-h.resourceHeight()))
}

func quotaLeft(l ofstats.Limit) string {
	return fmt.Sprintf("%g%%", float64(int((100-l.Used)*100+0.5))/100)
}

func quotaBar(l ofstats.Limit, n int) string {
	full := int((100-l.Used)*float64(n)/100 + 0.5)
	return strings.Repeat("█", full) + strings.Repeat("░", n-full)
}

func (e resourceEntry) lines(width int, motion quotaMotion, bars map[quotaKey]int) []string {
	a, u := e.account, e.usage
	lines := []string{blue.Render(one(strings.Join([]string{a.Name, a.Plan, a.State}, " ")))}
	if len(a.Limits) == 0 {
		lines = append(lines, muted.Render(tr("暂无额度数据", "No quota data")))
	}
	now := time.Now()
	for _, l := range a.Limits {
		label := fmt.Sprintf(tr("剩余 %s", "%s left"), quotaLeft(l))
		title := one(l.Title)
		n := max(5, min(20, width-ansi.StringWidth(label+title)-4))
		if bars != nil {
			bars[quotaKey{a.Name, a.Agent, l.Title}] = len(lines)
		}
		line := label + "  " + motion.bar(a, l, n) + "  " + title
		if l.Used >= 95 {
			line = warnStyle.Render(line)
		}
		lines = append(lines, line)
		if series, ok := e.history[l.Title]; ok {
			if eta, ok := series.estimate(now); ok {
				when := eta.Local().Format("01-02 15:04")
				if eta.Sub(now) < time.Minute {
					when = tr("不到 1 分钟", "<1 min")
				}
				lines = append(lines, warnStyle.Render(tr("预计用尽 ", "Est. empty ")+when))
			} else if n := len(series.samples); n > 0 && l.Used < 100 && series.reset.After(now) {
				span := int(series.samples[n-1].At.Sub(series.samples[0].At) / time.Minute)
				lines = append(lines, muted.Render(fmt.Sprintf(tr("样本 %d · 跨度 %d 分钟", "Samples %d · span %d min"), n, span)))
			}
		}
		if l.Resets != "" {
			label := one(l.Resets)
			if at, err := time.Parse(time.RFC3339, l.Resets); err == nil {
				label = at.Local().Format("2006-01-02 15:04")
			}
			lines = append(lines, muted.Render(tr("重置 ", "Reset ")+label))
		}
	}
	if len(u.Days) == 0 {
		msg := tr("暂无用量数据", "No usage data")
		if u.Partial {
			msg = tr("部分数据 · ", "Partial · ") + msg
		}
		return append(lines, muted.Render(msg))
	}
	title := tr("每日 Token", "Daily tokens")
	if u.Partial {
		title = tr("部分数据", "Partial") + " · " + title
	}
	var peak int64
	for _, d := range u.Days {
		peak = max(peak, d.Tokens)
	}
	if len(u.Days) > 1 && peak > 0 {
		var trend strings.Builder
		levels := []rune("▁▂▃▄▅▆▇█")
		n := min(len(u.Days), max(2, min(24, width-ansi.StringWidth(title)-2)))
		for _, d := range u.Days[len(u.Days)-n:] {
			trend.WriteRune(levels[int(float64(d.Tokens)/float64(peak)*7)])
		}
		title += " →" + trend.String()
	}
	lines = append(lines, blue.Render(title))
	for i := len(u.Days) - 1; i >= 0; i-- {
		d := u.Days[i]
		n := 0
		if d.Tokens > 0 {
			n = max(1, int(float64(d.Tokens)/float64(peak)*float64(min(40, max(1, width-23)))))
		}
		lines = append(lines, fmt.Sprintf("%s %10d %s", one(d.Day), d.Tokens, blue.Render(strings.Repeat("━", n))))
	}
	return lines
}

func (h *ProjectHub) resourceDetails(bars map[quotaKey]int) []string {
	b := h.resources
	body := b.entries[b.pos].lines(h.detailWidth(), h.quota, bars)
	if h.routes != nil {
		for k := range bars {
			bars[k]++
		}
		body = slices.Insert(body, 1, muted.Render(tr("e 路由预览 · 实际未知", "e Preview · Actual unknown")))
	}
	return body
}

func tightestLimit(a ofstats.Account) ofstats.Limit {
	l := a.Limits[0]
	for _, window := range a.Limits[1:] {
		if window.Used > l.Used {
			l = window
		}
	}
	return l
}

func (h *ProjectHub) resourceWindow(bars map[quotaKey]int) []string {
	body := h.resourceDetails(bars)
	n := h.resourceHeight()
	start := min(h.resources.scroll, max(0, len(body)-n))
	end := min(len(body), start+n)
	for k, i := range bars {
		if i < start || i >= end {
			delete(bars, k)
		}
	}
	return body[start:end]
}

func (h *ProjectHub) resourceView() tea.View {
	b := h.resources
	head := []string{h.imports.header(true, h.width)}
	footer := tr("←→ 账号 ↑↓ 滚动 r 刷新 q 退", "←→ Acct ↑↓ r Reload q Quit")
	if h.routes != nil {
		footer = tr("e 路由 ←→ 账号 ↑↓ r 刷新 q", "e Routes ←→ Acct ↑↓ r Load q")
	}
	if h.width >= 48 {
		footer = tr("←→ 账号  ↑↓ 滚动  r 刷新  q 退出", "←→ Account  ↑↓ Scroll  r Reload  q Quit")
		if h.routes != nil {
			footer = tr("e 路由  ", "e Routes ") + footer
		}
	}
	if len(b.entries) == 0 {
		return h.page(append(head, tr("没有账号", "No accounts")), footer)
	}
	order := b.grouped()
	pos := slices.Index(order, b.pos)
	if h.width >= 48 {
		head[0] = fill(head[0], h.width-12) + blue.Render(fmt.Sprintf("%d / %d", pos+1, len(order)))
	}
	previous := ""
	row := func(i, w int) string {
		a := b.entries[order[i]].account
		agent := nonEmpty(one(a.Agent), tr("未分组", "Other"))
		if strings.EqualFold(agent, previous) {
			agent = "└"
		} else {
			previous = agent
		}
		cursor := "  "
		if order[i] == b.pos {
			cursor = "> "
		}
		left := ""
		if len(a.Limits) > 0 {
			// The tightest window limits routing even when the first is nearly full.
			l := tightestLimit(a)
			left = " " + quotaLeft(l)
			if w >= quotaSummaryWidth {
				left = " " + fill(one(l.Title), 6) + " " + h.quota.bar(a, l, 7) + left
			}
		}
		name := fill(agent, min(11, w/4)) + " " + one(a.Name)
		line := cursor + fill(name, w-2-ansi.StringWidth(left)) + left
		if order[i] == b.pos {
			return selectedRow.Render(line)
		}
		return line
	}
	return h.columns(head, len(order), pos, row, h.resourceWindow(nil), footer)
}
