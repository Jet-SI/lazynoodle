package tui

import (
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/ofstats"
)

type quotaKey struct{ name, agent, title string }
type quotaTick uint64

type quotaMotion struct {
	ticket   quotaTick
	from     map[quotaKey]float64
	start    time.Time
	progress float64
	interval time.Duration
}

const quotaDuration = 500 * time.Millisecond
const quotaSummaryWidth = 46

// Narrow account lists show percentages only. Only the selected account
// has a bar in the detail view, even in a narrow split layout.
func (h *ProjectHub) quotaDetailsOnly() bool {
	width := h.width
	if h.split() {
		width /= 2
	}
	return width < quotaSummaryWidth
}

func (h *ProjectHub) trimQuotaMotion() {
	if h.quota.from == nil {
		return
	}
	h.filterQuotaKeys(h.quota.from)
	if len(h.quota.from) == 0 {
		h.quota.stop()
	}
}

func (h *ProjectHub) filterQuotaKeys(values map[quotaKey]float64) {
	if !h.quotaDetailsOnly() || len(values) == 0 {
		return
	}
	a := h.resources.entries[h.resources.pos].account
	for k := range values {
		if k.name != a.Name || k.agent != a.Agent {
			delete(values, k)
		}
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
	before := quotaValues(old)
	inFlight := previous.interval == delay && now.Sub(previous.start) < quotaDuration
	changed := false
	after := quotaValues(h.resources)
	h.filterQuotaKeys(after)
	for k, used := range after {
		v, ok := before[k]
		if !ok || v < 0 || used < 0 {
			continue
		}
		_, moving := previous.from[k]
		if v == used && !(inFlight && moving) {
			continue
		}
		if m.from == nil {
			m.from = make(map[quotaKey]float64)
		}
		changed = changed || v != used
		m.from[k] = v
	}
	if len(m.from) == 0 {
		return nil
	}
	if !changed {
		// Keep the outstanding tick and deadline, dropping removed keys.
		for k := range m.from {
			m.from[k] = previous.from[k]
		}
		m.start, m.interval, m.progress = previous.start, previous.interval, previous.progress
		return nil
	}
	if inFlight {
		for k, v := range m.from {
			m.from[k] = previous.display(k, v)
		}
	}
	m.start, m.interval = now, delay
	return m.next()
}

func (m *quotaMotion) next() tea.Cmd {
	m.ticket++
	ticket := m.ticket
	return tea.Tick(m.interval, func(time.Time) tea.Msg { return ticket })
}

func (h *ProjectHub) advanceQuota(tick quotaTick, now time.Time) tea.Cmd {
	m := &h.quota
	if m.from == nil || tick != m.ticket {
		return nil
	}
	elapsed := now.Sub(m.start)
	if elapsed >= quotaDuration || elapsed+m.interval > 600*time.Millisecond || h.quotaInterval() != m.interval {
		m.stop()
		return nil
	}
	m.progress = float64(elapsed) / float64(quotaDuration)
	return m.next()
}

func (m quotaMotion) display(k quotaKey, used float64) float64 {
	if start, ok := m.from[k]; ok {
		return start + (used-start)*m.progress
	}
	return used
}

func (m quotaMotion) bar(a ofstats.Account, l ofstats.Limit, n int) string {
	l.Used = m.display(quotaKey{a.Name, a.Agent, l.Title}, l.Used)
	return quotaBar(l, n)
}
