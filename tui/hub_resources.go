package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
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
	h.resources = book
	h.tab = 4
	return nil
}

func (h *ProjectHub) resourceKey(key string) {
	b := h.resources
	if len(b.entries) == 0 {
		return
	}
	switch key {
	case "right", "l":
		b.pos = (b.pos + 1) % len(b.entries)
		b.scroll = 0
	case "left", "h":
		b.pos = (b.pos + len(b.entries) - 1) % len(b.entries)
		b.scroll = 0
	case "down", "j":
		b.scroll++
	case "up", "k":
		b.scroll--
	case "home", "g":
		b.scroll = 0
	case "end", "G":
		b.scroll = len(b.entries[b.pos].lines(h.width))
	}
	b.scroll = max(0, min(b.scroll, len(b.entries[b.pos].lines(h.width))-(h.height-4)))
}

func (e resourceEntry) lines(width int) []string {
	a, u := e.account, e.usage
	lines := []string{one(strings.Join([]string{a.Agent, a.Plan, a.State}, " "))}
	if lines[0] == "" {
		lines = nil
	}
	if len(a.Limits) == 0 {
		lines = append(lines, muted.Render(tr("暂无额度数据", "No quota data")))
	}
	now := time.Now()
	for _, l := range a.Limits {
		label := fmt.Sprintf(tr("剩余 %g%%", "%g%% left"), float64(int((100-l.Used)*100+0.5))/100)
		if l.Used >= 95 {
			label = warnStyle.Render(label)
		}
		lines = append(lines, label+"  "+one(l.Title))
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
	title := tr("每日 Token · 最新在前", "Daily tokens · newest first")
	if u.Partial {
		title = tr("部分数据 · 每日 Token", "Partial · daily tokens")
	}
	lines = append(lines, blue.Render(title))
	if len(u.Days) == 0 {
		return append(lines, muted.Render(tr("暂无用量数据", "No usage data")))
	}
	var peak int64
	for _, d := range u.Days {
		peak = max(peak, d.Tokens)
	}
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

func (h *ProjectHub) resourceView() tea.View {
	b := h.resources
	lines := []string{blue.Render(h.tabs()), h.imports.header(true, h.width)}
	if len(b.entries) == 0 {
		lines = append(lines, tr("没有账号", "No accounts"))
	} else {
		e := b.entries[b.pos]
		lines = append(lines, selectedRow.Render(fill(fmt.Sprintf("%d/%d  %s", b.pos+1, len(b.entries), one(e.account.Name)), h.width)))
		body := e.lines(h.width)
		n := h.height - 4
		start := min(b.scroll, max(0, len(body)-n))
		lines = append(lines, body[start:min(len(body), start+n)]...)
	}
	if h.routes != nil {
		lines = append(lines, tr("e 路由 ←→ 账号 r 刷新 q 退", "e Routes ←→ Acct r Load q"))
	} else {
		lines = append(lines, tr("←→ 账号 ↑↓ 滚动 r 刷新 q 退", "←→ Acct ↑↓ r Reload q Quit"))
	}
	for i, s := range lines {
		lines[i] = fill(s, h.width)
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}
