package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/ofstats"
)

// The export has no observation ID. Use accounts file modification time,
// never the UI poll time or the independent token usage file's timestamp.
type quotaSeries struct {
	reset   time.Time
	samples []ofstats.Sample
}

func (b *resourceBook) observe(previous *resourceBook, stamp, now time.Time) {
	if stamp.IsZero() || stamp.After(now) || now.Sub(stamp) > time.Hour {
		return
	}
	prior := make(map[string]*resourceEntry)
	if previous != nil {
		for i := range previous.entries {
			e := &previous.entries[i]
			prior[e.account.Name] = e
		}
	}
	for i := range b.entries {
		e := &b.entries[i]
		a := e.account
		if a.State != "in" || len(a.Limits) == 0 {
			continue
		}
		old := prior[a.Name]
		if old != nil && (old.account.Agent != a.Agent || old.account.Plan != a.Plan) {
			old = nil
		}
		counts := map[string]int{}
		for _, l := range a.Limits {
			counts[l.Title]++
		}
		e.history = map[string]quotaSeries{}
		for _, l := range a.Limits {
			reset, err := time.Parse(time.RFC3339, l.Resets)
			if err != nil || !reset.After(now) || counts[l.Title] != 1 {
				continue
			}
			series := quotaSeries{reset: reset}
			if old != nil {
				prev := old.history[l.Title]
				if prev.reset.Equal(reset) {
					series = prev
				}
			}
			series.add(ofstats.Sample{At: stamp, Used: l.Used}, now)
			e.history[l.Title] = series
		}
	}
}

func (s *quotaSeries) add(sample ofstats.Sample, now time.Time) {
	v := s.samples
	for len(v) > 0 && now.Sub(v[0].At) > time.Hour {
		v = v[1:]
	}
	if len(v) > 0 {
		last := v[len(v)-1]
		switch {
		case last.At.Equal(sample.At) && last.Used == sample.Used:
			s.samples = v
			return
		case !sample.At.After(last.At) || sample.Used < last.Used:
			v = nil
		case sample.At.Truncate(time.Minute).Equal(last.At.Truncate(time.Minute)):
			// Keep only the last observation per minute, even during rapid manual refresh.
			v = v[:len(v)-1]
		}
	}
	s.samples = append(v, sample)
}

func (s quotaSeries) estimate(now time.Time) (time.Time, bool) {
	if len(s.samples) == 0 || now.Sub(s.samples[0].At) > time.Hour {
		return time.Time{}, false
	}
	return ofstats.Forecast(s.samples, s.reset, now)
}

// Expire predictions even if no schedulers are connected and watch is off.
type forecastExpiry struct{ at time.Time }

func (h *ProjectHub) scheduleExpiry(now time.Time) tea.Cmd {
	if h.resources == nil || h.imports.resources.failed {
		return nil
	}
	var next time.Time
	for _, e := range h.resources.entries {
		for _, s := range e.history {
			when, ok := s.estimate(now)
			if !ok {
				continue
			}
			stale := s.samples[len(s.samples)-1].At.Add(15*time.Minute + time.Second)
			if stale.Before(when) {
				when = stale
			}
			cutoff := s.samples[0].At.Add(time.Hour + time.Second)
			if cutoff.Before(when) {
				when = cutoff
			}
			if when.After(now) && (next.IsZero() || when.Before(next)) {
				next = when
			}
		}
	}
	if next.IsZero() || !h.expiry.IsZero() && !next.Before(h.expiry) {
		return nil
	}
	h.expiry = next
	return tea.Tick(next.Sub(now), func(time.Time) tea.Msg { return forecastExpiry{next} })
}
