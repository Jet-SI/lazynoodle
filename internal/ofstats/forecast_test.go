package ofstats

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestForecast(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	reset := now.Add(time.Hour)
	zero := time.Time{}
	series := func(end time.Time, values ...float64) []Sample {
		out := make([]Sample, len(values))
		for i, v := range values {
			out[i] = Sample{end.Add(time.Duration(i+1-len(values)) * 5 * time.Minute), v}
		}
		return out
	}
	base := series(now, 40, 50, 60)
	eta := now.Add(20 * time.Minute)
	change := func(i int, at time.Time) []Sample {
		s := slices.Clone(base)
		s[i].At = at
		return s
	}
	tiny := math.SmallestNonzeroFloat64
	// time.Time stores seconds relative to year 1. Leave just one minute
	// before its upper bound so an overflowing Add could appear before reset.
	limit := time.Unix(math.MaxInt64+zero.Unix(), 999999999)
	late := limit.Add(-time.Minute - 1)
	for _, tc := range []struct {
		name             string
		samples          []Sample
		reset, now, want time.Time
	}{
		{"minimum span and rises", base, reset, now, eta},
		{"zero usage and fractional values", series(now, 0, 12.5, 25), reset, now, now.Add(30 * time.Minute)},
		{"irregular intervals", change(1, now.Add(-time.Second)), reset, now, eta},
		{"plateaus", series(now, 20, 20, 30, 60, 60), reset, now, eta},
		{"oldest fresh sample", series(now.Add(-15*time.Minute), 40, 50, 60), reset, now, now.Add(5 * time.Minute)},
		{"just before reset", base, eta.Add(1), now, eta},
		{"just after now", series(now.Add(-10*time.Minute+1), 0, 25, 50), reset, now, now.Add(1)},
		{"empty", nil, reset, now, zero},
		{"two samples", []Sample{base[0], base[2]}, reset, now, zero},
		{"short span", change(0, base[0].At.Add(1)), reset, now, zero},
		{"flat", series(now, 40, 40, 40), reset, now, zero},
		{"one rise", series(now, 40, 40, 60), reset, now, zero},
		{"rollback", series(now, 40, 55, 50, 70), reset, now, zero},
		{"zero sample time", change(0, zero), reset, now, zero},
		{"zero now", series(zero.Add(-time.Minute), 40, 50, 60), reset, zero, zero},
		{"zero reset", series(zero.Add(-time.Hour), 40, 50, 60), zero, zero.Add(-time.Hour), zero},
		{"duplicate", change(1, base[0].At), reset, now, zero},
		{"reversed", change(1, base[0].At.Add(-1)), reset, now, zero},
		{"future", change(2, now.Add(1)), reset, now, zero},
		{"stale", series(now.Add(-15*time.Minute-1), 40, 50, 60), reset, now, zero},
		{"negative", series(now, -tiny, 50, 60), reset, now, zero},
		{"above 100", series(now, 40, 50, math.Nextafter(100, 101)), reset, now, zero},
		{"exhausted", series(now, 40, 50, 100), reset, now, zero},
		{"NaN", series(now, 40, 50, math.NaN(), 60, 70), reset, now, zero},
		{"positive infinity", series(now, 40, 50, math.Inf(1)), reset, now, zero},
		{"negative infinity", series(now, math.Inf(-1), 50, 60), reset, now, zero},
		{"subnormal growth", series(now, 0, tiny, 2*tiny), limit, now, zero},
		{"duration overflow", series(now, 0, 1e-7, 2e-7), limit, now, zero},
		{"span overflow", []Sample{{now.AddDate(-500, 0, 0), 0}, base[1], base[2]}, limit, now, zero},
		{"time overflow", series(late, 40, 50, 60), limit, late, zero},
		{"reset now", base, now, now, zero},
		{"past reset", base, now.Add(-1), now, zero},
		{"at reset", base, eta, now, zero},
		{"after reset", base, eta.Add(-1), now, zero},
		{"at now", series(now.Add(-10*time.Minute), 0, 25, 50), reset, now, zero},
		{"before now", series(now.Add(-10*time.Minute-1), 0, 25, 50), reset, now, zero},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.samples)
			got, ok := Forecast(tc.samples, tc.reset, tc.now)
			if ok != !tc.want.IsZero() || got != tc.want {
				t.Fatalf("Forecast = (%v, %t), want (%v, %t)", got, ok, tc.want, !tc.want.IsZero())
			}
			for i, s := range before {
				if s.At != tc.samples[i].At || math.Float64bits(s.Used) != math.Float64bits(tc.samples[i].Used) {
					t.Fatalf("sample %d changed", i)
				}
			}
		})
	}
}
