package tui

import (
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/ofstats"
)

type quotaKey struct{ name, agent, title string }
type quotaTick uint64

type quotaTransition struct {
	from     float64
	start    time.Time
	progress float64
}

type quotaMotion struct {
	ticket   quotaTick
	bars     map[quotaKey]quotaTransition
	interval time.Duration
}

const quotaDuration = 500 * time.Millisecond
const quotaSummaryWidth = 46

// Use the same detail rows, summary window and limiting quota as the view.
// Recompute only on refresh or navigation, never on animation ticks.
func (h *ProjectHub) visibleQuotaBars() map[quotaKey]int {
	bars := make(map[quotaKey]int)
	b := h.resources
	if len(b.entries) == 0 {
		return bars
	}
	details := h.resourceWindow(bars)
	order := b.grouped()
	width, start, n := h.columnWindow(1, len(order), slices.Index(order, b.pos), len(details))
	if width >= quotaSummaryWidth {
		for _, idx := range order[start:min(len(order), start+n)] {
			a := b.entries[idx].account
			if len(a.Limits) > 0 {
				bars[quotaKey{a.Name, a.Agent, tightestLimit(a).Title}] = -1
			}
		}
	}
	return bars
}

func (h *ProjectHub) trimQuotaMotion() {
	if h.quota.bars == nil {
		return
	}
	visible := h.visibleQuotaBars()
	for k := range h.quota.bars {
		if _, ok := visible[k]; !ok {
			delete(h.quota.bars, k)
		}
	}
	if len(h.quota.bars) == 0 {
		h.quota.stop()
	}
}

func (h *ProjectHub) quotaInterval() time.Duration {
	if h.tab != 4 || h.width < minCols || h.height < minRows ||
		h.routes != nil && h.routes.open ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("LAZYNOODLE_MOTION")), "off") {
		return 0
	}
	if h.width < 80 || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != "" {
		return time.Second / 4
	}
	return (time.Second + 11) / 12
}

// Duplicate titles have no stable identity across reordered exports.
// Used is always in [0,100], so a negative value marks an ambiguous key.
func quotaValues(book *resourceBook) map[quotaKey]float64 {
	values := make(map[quotaKey]float64)
	for _, e := range book.entries {
		a := e.account
		for _, l := range a.Limits {
			key := quotaKey{a.Name, a.Agent, l.Title}
			if _, exists := values[key]; exists {
				values[key] = -1
			} else {
				values[key] = l.Used
			}
		}
	}
	return values
}

func (m *quotaMotion) stop() {
	*m = quotaMotion{ticket: m.ticket}
}

func (h *ProjectHub) startQuotaMotion(old *resourceBook, now time.Time) tea.Cmd {
	m := &h.quota
	previous := *m
	m.stop()
	delay := h.quotaInterval()
	if delay == 0 || old == nil || len(old.entries) == 0 {
		return nil
	}
	before, after := quotaValues(old), quotaValues(h.resources)
	retained := false
	for k := range h.visibleQuotaBars() {
		v, ok := before[k]
		used, exists := after[k]
		if !ok || !exists || v < 0 || used < 0 {
			continue
		}
		bar, moving := previous.bars[k]
		moving = moving && previous.interval == delay && now.Sub(bar.start) < quotaDuration
		if v == used {
			if !moving {
				continue
			}
			retained = true
		} else {
			if moving {
				v = previous.display(k, v)
			}
			bar = quotaTransition{from: v, start: now}
		}
		if m.bars == nil {
			m.bars = make(map[quotaKey]quotaTransition)
		}
		m.bars[k] = bar
	}
	if len(m.bars) == 0 {
		return nil
	}
	m.interval = delay
	if retained {
		// Keep the outstanding tick: another account must not postpone this frame.
		return nil
	}
	return m.next()
}

func (m *quotaMotion) next() tea.Cmd {
	m.ticket++
	ticket := m.ticket
	return tea.Tick(m.interval, func(time.Time) tea.Msg { return ticket })
}

func (h *ProjectHub) advanceQuota(tick quotaTick, now time.Time) tea.Cmd {
	m := &h.quota
	if m.bars == nil || tick != m.ticket {
		return nil
	}
	if h.quotaInterval() != m.interval {
		m.stop()
		return nil
	}
	for k, bar := range m.bars {
		elapsed := now.Sub(bar.start)
		if elapsed >= quotaDuration || elapsed+m.interval > 600*time.Millisecond {
			delete(m.bars, k)
			continue
		}
		bar.progress = float64(max(0, elapsed)) / float64(quotaDuration)
		m.bars[k] = bar
	}
	if len(m.bars) == 0 {
		m.stop()
		return nil
	}
	return m.next()
}

func (m quotaMotion) display(k quotaKey, used float64) float64 {
	if bar, ok := m.bars[k]; ok {
		return bar.from + (used-bar.from)*bar.progress
	}
	return used
}

func (m quotaMotion) bar(a ofstats.Account, l ofstats.Limit, n int) string {
	l.Used = m.display(quotaKey{a.Name, a.Agent, l.Title}, l.Used)
	return quotaBar(l, n)
}
