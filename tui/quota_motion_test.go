package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/ofstats"
)

func quotaFixture(t *testing.T) *ProjectHub {
	t.Helper()
	for _, key := range []string{"LAZYNOODLE_MOTION", "SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY"} {
		t.Setenv(key, "")
	}
	return &ProjectHub{tab: 4, width: 120, height: 24, resources: &resourceBook{entries: []resourceEntry{quotaEntry("a", 20)}}}
}

func quotaEntry(name string, values ...float64) resourceEntry {
	a := ofstats.Account{Name: name, Agent: "codex"}
	for i, v := range values {
		a.Limits = append(a.Limits, ofstats.Limit{Title: []string{"day", "week", "week"}[i], Used: v})
	}
	return resourceEntry{account: a}
}

func quotaRefresh(h *ProjectHub, entries ...resourceEntry) tea.Cmd {
	h.imports.resources.pending = true
	_, cmd := h.Update(importResult{resources: true, fresh: &ProjectHub{resources: &resourceBook{entries: entries}}})
	return cmd
}

func TestQuotaMotionMatchAndRender(t *testing.T) {
	h := quotaFixture(t)
	h.resources.entries = []resourceEntry{quotaEntry("a", 20, 60), quotaEntry("b", 10), quotaEntry("c", 10, 20, 30)}
	a := quotaEntry("a", 80, 30)
	limits := a.account.Limits
	limits[0], limits[1] = limits[1], limits[0]
	if quotaRefresh(h, quotaEntry("b", 40), a, quotaEntry("c", 10, 50), quotaEntry("d", 90)) == nil {
		t.Fatal("missing tick")
	}
	m := &h.quota
	if h.resources.pos != 1 || len(m.bars) != 3 || m.bars[quotaKey{"b", "codex", "day"}].from != 10 || m.bars[quotaKey{"a", "codex", "week"}].from != 60 {
		t.Fatalf("bad match: %+v", m.bars)
	}
	check := func(used float64) {
		t.Helper()
		view := ansi.Strip(h.View().Content)
		for _, n := range []int{7, 20} {
			if !strings.Contains(view, quotaBar(ofstats.Limit{Used: used}, n)) {
				t.Fatalf("missing bar %v/%d in %s", used, n, view)
			}
		}
		if strings.Count(view, "20%") < 2 || limits[1].Used != 80 {
			t.Fatalf("actual percentage delayed: %s", view)
		}
	}
	check(20)
	first := m.ticket
	if h.advanceQuota(first, m.bars[quotaKey{"a", "codex", "day"}].start.Add(quotaDuration/2)) == nil {
		t.Fatal("ended early")
	}
	check(50)
	if _, cmd := h.Update(first); cmd != nil {
		t.Fatal("duplicate tick")
	}
	check(50)
	stale := m.ticket
	quotaRefresh(h, quotaEntry("a", 90))
	if _, cmd := h.Update(stale); cmd != nil || m.bars[quotaKey{"a", "codex", "day"}].from != 50 || m.bars[quotaKey{"a", "codex", "day"}].progress != 0 {
		t.Fatal("stale frame or discontinuous refresh")
	}
}

func TestQuotaMotionDisabled(t *testing.T) {
	for name, setup := range map[string]func(*ProjectHub){
		"initial":     func(h *ProjectHub) { h.resources = nil },
		"unchanged":   func(h *ProjectHub) { h.resources.entries[0] = quotaEntry("a", 80) },
		"hidden":      func(h *ProjectHub) { h.tab = 1 },
		"editing":     func(h *ProjectHub) { h.routes = &routeEditor{open: true, edit: true} },
		"narrow":      func(h *ProjectHub) { h.width = minCols - 1 },
		"short":       func(h *ProjectHub) { h.height = minRows - 1 },
		"off":         nil,
		"new account": func(h *ProjectHub) { h.resources.entries[0] = quotaEntry("b", 10) },
	} {
		t.Run(name, func(t *testing.T) {
			h := quotaFixture(t)
			if setup == nil {
				t.Setenv("LAZYNOODLE_MOTION", " OFF ")
			} else {
				setup(h)
			}
			if quotaRefresh(h, quotaEntry("a", 80)) != nil || h.quota.bars != nil || h.resources.entries[0].account.Limits[0].Used != 80 {
				t.Fatal("expected immediate refresh without motion")
			}
		})
	}
	h := quotaFixture(t)
	h.imports.resources.pending = true
	if _, cmd := h.Update(importResult{resources: true, err: errors.New("failed")}); cmd != nil || h.resources.entries[0].account.Limits[0].Used != 20 {
		t.Fatal("failed import changed quota")
	}
}

func TestQuotaMotionClock(t *testing.T) {
	for _, env := range []string{"local", "narrow", "SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT"} {
		t.Run(env, func(t *testing.T) {
			h := quotaFixture(t)
			h.width = 80
			fps := 4
			switch env {
			case "local":
				fps = 12
			case "narrow":
				h.width = 79
			default:
				t.Setenv(env, "1")
			}
			h.imports.resources.watching = true
			cmd := quotaRefresh(h, quotaEntry("a", 80))
			m := &h.quota
			if cmd == nil || m.interval*time.Duration(fps) < time.Second {
				t.Fatal("invalid frame interval", m.interval)
			}
			book, state := h.resources, h.imports
			var elapsed time.Duration
			for cmd != nil {
				elapsed += m.interval
				if elapsed > 600*time.Millisecond || m.interval == 0 {
					t.Fatal("unbounded animation")
				}
				cmd = h.advanceQuota(m.ticket, m.bars[quotaKey{"a", "codex", "day"}].start.Add(elapsed))
			}
			if elapsed < quotaDuration || m.bars != nil || h.resources != book || h.imports != state {
				t.Fatal("unexpected final state")
			}
			if _, cmd = h.Update(m.ticket); cmd != nil {
				t.Fatal("restarted after completion")
			}
		})
	}
}

func TestQuotaMotionNavigation(t *testing.T) {
	h := quotaFixture(t)
	h.height = minRows
	h.routes = &routeEditor{}
	entry := quotaEntry("a", 80)
	entry.usage.Days = make([]ofstats.Day, 20)
	quotaRefresh(h, entry)
	h.Update(tea.KeyPressMsg{Code: 'j'})
	if h.resources.scroll != 1 {
		t.Fatal("scroll")
	}
	next := quotaEntry("a", 40)
	next.usage = entry.usage
	quotaRefresh(h, quotaEntry("b", 10), next)
	tick := h.quota.ticket
	h.Update(tea.KeyPressMsg{Code: 'e'})
	if !h.routes.open || h.routes.pos != 1 || h.resources.scroll != 1 || h.quota.bars != nil {
		t.Fatal("route or scroll changed")
	}
	h.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if _, cmd := h.Update(tick); cmd != nil || h.routes.open {
		t.Fatal("stale tick after editor")
	}
	for i, msg := range []tea.Msg{tea.KeyPressMsg{Code: '1'}, tea.WindowSizeMsg{Width: 80, Height: minRows - 1}} {
		h.tab = 4
		quotaRefresh(h, quotaEntry("a", float64(60+i)))
		if h.quota.bars == nil {
			t.Fatal("expected motion")
		}
		h.Update(msg)
		if h.quota.bars != nil {
			t.Fatal("hidden animation")
		}
	}
}

func TestQuotaMotionDuplicateRefresh(t *testing.T) {
	h := quotaFixture(t)
	quotaRefresh(h, quotaEntry("a", 90))
	m := &h.quota
	h.advanceQuota(m.ticket, m.bars[quotaKey{"a", "codex", "day"}].start.Add(200*time.Millisecond))
	k := quotaKey{"a", "codex", "day"}
	start, ticket, shown := m.bars[quotaKey{"a", "codex", "day"}].start, m.ticket, m.display(k, 90)
	if quotaRefresh(h, quotaEntry("a", 90)) != nil || m.ticket != ticket || m.bars[quotaKey{"a", "codex", "day"}].start != start || m.display(k, 90) != shown {
		t.Fatalf("duplicate refresh moved %v to %v", shown, m.display(k, 90))
	}
	if h.advanceQuota(ticket, start.Add(300*time.Millisecond)) == nil || m.display(k, 90) <= shown {
		t.Fatal("lost pending tick")
	}
	if h.advanceQuota(m.ticket, start.Add(quotaDuration)) != nil || m.bars != nil {
		t.Fatal("deadline extended")
	}
}

func TestQuotaMotionPartialRefresh(t *testing.T) {
	h := quotaFixture(t)
	h.resources.entries = append(h.resources.entries, quotaEntry("b", 10), quotaEntry("c", 10))
	quotaRefresh(h, quotaEntry("a", 80), quotaEntry("b", 50), quotaEntry("c", 40))
	m := &h.quota
	h.advanceQuota(m.ticket, m.bars[quotaKey{"a", "codex", "day"}].start.Add(quotaDuration/2))
	ticket := m.ticket
	if quotaRefresh(h, quotaEntry("b", 50), quotaEntry("a", 80)) != nil || m.ticket != ticket || len(m.bars) != 2 {
		t.Fatal("removed account restarted motion")
	}
	if quotaRefresh(h, quotaEntry("b", 90), quotaEntry("a", 80)) != nil || m.ticket != ticket || m.display(quotaKey{"a", "codex", "day"}, 80) != 50 || m.display(quotaKey{"b", "codex", "day"}, 90) != 30 {
		t.Fatal("mixed refresh jumped")
	}
}

func TestQuotaMotionHiddenAccount(t *testing.T) {
	for width, visible := range map[int]bool{38: false, 45: false, 46: true, 79: true, 80: false, 91: false, 92: true} {
		h := quotaFixture(t)
		h.width, h.height = width, 40
		h.resources.entries = append(h.resources.entries, quotaEntry("b", 20))
		cmd := quotaRefresh(h, quotaEntry("a", 20), quotaEntry("b", 90))
		if (cmd != nil) != visible || (h.quota.bars != nil) != visible {
			t.Errorf("width %d: expected animation %t", width, visible)
		}
		if h.resources.entries[1].account.Limits[0].Used != 90 {
			t.Fatal("missed account update")
		}
		if !visible {
			if quotaRefresh(h, quotaEntry("a", 80), quotaEntry("b", 90)) == nil {
				t.Fatal("visible detail did not animate")
			}
			h.Update(tea.KeyPressMsg{Code: tea.KeyRight})
			if h.quota.bars != nil {
				t.Fatal("hidden detail kept ticking")
			}
		}
	}
}

func TestQuotaMotionViewport(t *testing.T) {
	h := quotaFixture(t)
	h.width, h.height = 38, 14
	entry := func(v float64) resourceEntry {
		e := quotaEntry("a", v)
		e.usage.Days = make([]ofstats.Day, 30)
		return e
	}
	h.resources.entries[0] = entry(20)
	h.resourceKey("end")
	if quotaRefresh(h, entry(90)) != nil {
		t.Error("scrolled detail scheduled a tick")
	}
	h.resourceKey("home")
	if quotaRefresh(h, entry(60)) == nil {
		t.Fatal("visible detail did not animate")
	}
	h.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if h.quota.bars != nil {
		t.Error("scrolling away kept clock alive")
	}
	h = quotaFixture(t)
	h.resources.entries = append(h.resources.entries, quotaEntry("b", 20, 90))
	if quotaRefresh(h, quotaEntry("a", 20), quotaEntry("b", 80, 90)) != nil {
		t.Error("hidden secondary window scheduled a tick")
	}
}

func TestQuotaMotionIndependentDeadline(t *testing.T) {
	h := quotaFixture(t)
	h.resources.entries = append(h.resources.entries, quotaEntry("b", 20))
	quotaRefresh(h, quotaEntry("a", 90), quotaEntry("b", 20))
	start := h.quota.bars[quotaKey{"a", "codex", "day"}].start
	h.advanceQuota(h.quota.ticket, start.Add(333*time.Millisecond))
	old := h.resources
	h.resources = &resourceBook{entries: []resourceEntry{quotaEntry("a", 90), quotaEntry("b", 80)}}
	h.startQuotaMotion(old, start.Add(400*time.Millisecond))
	h.advanceQuota(h.quota.ticket, start.Add(650*time.Millisecond))
	if got := h.quota.display(quotaKey{"a", "codex", "day"}, 90); got != 90 {
		t.Errorf("first bar extended: %v", got)
	}
	if got := h.quota.display(quotaKey{"b", "codex", "day"}, 80); got != 50 {
		t.Errorf("second bar jumped: %v", got)
	}
}

func TestQuotaMotionSummaryOutsideViewport(t *testing.T) {
	h := quotaFixture(t)
	h.height = minRows
	for _, name := range []string{"b", "c", "d", "e", "f", "g", "h", "i"} {
		h.resources.entries = append(h.resources.entries, quotaEntry(name, 20))
	}
	entries := append([]resourceEntry(nil), h.resources.entries...)
	entries[len(entries)-1] = quotaEntry("i", 80)
	if quotaRefresh(h, entries...) != nil {
		t.Fatal("offscreen account started clock")
	}
	entries = append([]resourceEntry(nil), entries...)
	entries[1] = quotaEntry("b", 80)
	if quotaRefresh(h, entries...) == nil {
		t.Fatal("visible summary did not animate")
	}
}
