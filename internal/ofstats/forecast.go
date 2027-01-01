package ofstats

import (
	"math"
	"math/big"
	"time"
)

// Sample records the percentage of a quota used at At.
type Sample struct {
	At   time.Time
	Used float64
}

// Forecast estimates exhaustion before reset from ordered samples collected
// within the past hour in a single quota period.
func Forecast(samples []Sample, reset, now time.Time) (time.Time, bool) {
	if len(samples) < 3 || now.IsZero() || reset.IsZero() || !reset.After(now) {
		return time.Time{}, false
	}

	rises := 0
	for i, s := range samples {
		if s.At.IsZero() || math.IsNaN(s.Used) || s.Used < 0 || s.Used > 100 {
			return time.Time{}, false
		}
		if i == 0 {
			continue
		}
		prev := samples[i-1]
		if !s.At.After(prev.At) || s.Used < prev.Used {
			return time.Time{}, false
		}
		if s.Used > prev.Used {
			rises++
		}
	}

	first, last := samples[0], samples[len(samples)-1]
	span := last.At.Sub(first.At)
	if rises < 2 || span < 10*time.Minute || last.Used == 100 ||
		last.At.After(now) || now.Sub(last.At) > 15*time.Minute {
		return time.Time{}, false
	}
	// Sub saturates when the actual interval exceeds a Duration.
	if !first.At.Add(span).Equal(last.At) {
		return time.Time{}, false
	}

	// Compute span * remaining / growth exactly, even for subnormal growth.
	// Truncate fractional nanoseconds only after checking the duration range.
	used := new(big.Rat).SetFloat64(last.Used)
	growth := new(big.Rat).Sub(used, new(big.Rat).SetFloat64(first.Used))
	delay := new(big.Rat).Sub(big.NewRat(100, 1), used)
	delay.Mul(delay, big.NewRat(int64(span), 1))
	delay.Quo(delay, growth)
	if delay.Cmp(big.NewRat(math.MaxInt64, 1)) > 0 {
		return time.Time{}, false
	}

	d := time.Duration(new(big.Int).Quo(delay.Num(), delay.Denom()).Int64())
	at := last.At.Add(d)
	if at.Sub(last.At) != d || !at.After(now) || !at.Before(reset) {
		return time.Time{}, false
	}
	return at, true
}
