package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/ofstats"
)

func TestHubQuotaForecast(t *testing.T) {
	old := english
	defer SetEnglish(old)
	now := time.Now().Truncate(time.Minute).Add(-time.Minute)
	file := filepath.Join(t.TempDir(), "quota.json")
	reset := now.Add(2 * time.Hour).UTC().Format(time.RFC3339)
	write := func(minutes, used int) {
		body := fmt.Sprintf(`{"version":1,"accounts":[{"name":"dev","agent":"Codex","state":"in","plan":"Plus","limits":[{"title":"5h","used":%d,"resets":%q}]}]}`, used, reset)
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := now.Add(time.Duration(minutes) * time.Minute)
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	write(-10, 60)
	h := &ProjectHub{width: 28, height: 10}
	if err := h.ImportResources(file, ""); err != nil {
		t.Fatal(err)
	}
	refresh := func() tea.Cmd {
		_, cmd := h.Update(tea.KeyPressMsg{Code: 'r'})
		if cmd == nil {
			t.Fatal("missing reload")
		}
		_, timer := h.Update(cmd())
		return timer
	}
	refresh()
	write(-5, 70)
	refresh()
	if !strings.Contains(h.View().Content, tr("样本 2", "Samples 2")) {
		t.Fatal(h.View().Content)
	}
	if n := len(h.resources.entries[0].history["5h"].samples); n != 2 {
		t.Fatal(n)
	}
	write(0, 80)
	if refresh() == nil {
		t.Fatal("missing expiration timer")
	}
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		view := ansi.Strip(h.View().Content)
		if !strings.Contains(view, now.Add(2*time.Hour).Format("2006-01-02 15:04")) {
			t.Fatal(view)
		}
		if !strings.Contains(view, tr("预计用尽 ", "Est. empty ")+now.Add(10*time.Minute).Format("01-02 15:04")) {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 28 {
				t.Fatal(line)
			}
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	refresh()
	if h.resources.entries[0].history != nil || strings.Contains(h.View().Content, "预计用尽") {
		t.Fatal("forecast survived failed refresh")
	}
}

func TestQuotaObservationIsolation(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	limit := ofstats.Limit{Title: "day", Used: 60, Resets: now.Add(time.Hour).Format(time.RFC3339)}
	account := ofstats.Account{Name: "a", Agent: "dev", State: "in", Plan: "Plus", Limits: []ofstats.Limit{limit}}
	book := func(a ofstats.Account) *resourceBook { return &resourceBook{entries: []resourceEntry{{account: a}}} }
	prior := book(account)
	prior.observe(nil, now.Add(-time.Minute), now)
	for _, mutate := range []func(*ofstats.Account){
		func(a *ofstats.Account) { a.Name = "b" },
		func(a *ofstats.Account) { a.Agent = "alt" },
		func(a *ofstats.Account) { a.Plan = "Pro" },
		func(a *ofstats.Account) { a.Limits[0].Resets = now.Add(2 * time.Hour).UTC().Format(time.RFC3339) },
		func(a *ofstats.Account) { a.Limits[0].Used = 50 },
	} {
		a := account
		a.Limits = []ofstats.Limit{limit}
		mutate(&a)
		b := book(a)
		b.observe(prior, now, now)
		if len(b.entries[0].history["day"].samples) != 1 {
			t.Fatal(a)
		}
	}
	for _, limits := range [][]ofstats.Limit{{limit, limit}, {{Title: "day", Resets: "tomorrow"}}} {
		a := account
		a.Limits = limits
		b := book(a)
		b.observe(prior, now, now)
		if len(b.entries[0].history) != 0 {
			t.Fatal(limits)
		}
	}
}

func TestQuotaSeriesWindow(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	s := quotaSeries{reset: now.Add(time.Hour)}
	for i := 0; i <= 3600; i++ {
		at := now.Add(time.Duration(i-3600) * time.Second)
		s.add(ofstats.Sample{At: at, Used: 20 + float64(i)/60}, at)
	}
	if len(s.samples) != 61 {
		t.Fatal(len(s.samples))
	}
	if _, ok := s.estimate(now); !ok {
		t.Fatal("expected estimate")
	}
	if _, ok := s.estimate(now.Add(16 * time.Minute)); ok {
		t.Fatal("old sample")
	}
	s.add(ofstats.Sample{At: now.Add(2 * time.Minute), Used: 81}, now.Add(2*time.Minute))
	if len(s.samples) != 60 {
		t.Fatal(len(s.samples))
	}
}

func TestHubForecastExpiry(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	s := quotaSeries{reset: now.Add(time.Hour), samples: []ofstats.Sample{
		{At: now.Add(-10 * time.Minute), Used: 60}, {At: now.Add(-5 * time.Minute), Used: 70}, {At: now, Used: 80},
	}}
	h := &ProjectHub{resources: &resourceBook{entries: []resourceEntry{{history: map[string]quotaSeries{"day": s}}}}}
	if h.scheduleExpiry(now) == nil || !h.expiry.Equal(now.Add(10*time.Minute)) {
		t.Fatal(h.expiry)
	}
	if h.scheduleExpiry(now) != nil {
		t.Fatal("duplicate timer")
	}
	h.Update(forecastExpiry{now})
	if h.expiry.IsZero() {
		t.Fatal("stale timer consumed newer deadline")
	}
}
