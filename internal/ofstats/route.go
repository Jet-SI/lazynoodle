package ofstats

import (
	"errors"
	"strings"
	"time"
)

// SelectAccount returns the largest minimum remaining percentage, breaking ties
// in allowed order. A pin bypasses only the automatic 5% reserve.
func SelectAccount(accounts []Account, provider, pin string, allowed []string, now time.Time) (name string, remaining float64, err error) {
	var matches func(string) bool
	switch {
	case strings.EqualFold(provider, "codex"):
		matches = func(agent string) bool { return strings.EqualFold(agent, "Codex") }
	case strings.EqualFold(provider, "claude"):
		matches = func(agent string) bool {
			return strings.EqualFold(agent, "Claude Code") || strings.EqualFold(agent, "Claude")
		}
	default:
		return "", 0, errors.New("route: unsupported provider")
	}

	byName := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		if _, exists := byName[a.Name]; exists || strings.TrimSpace(a.Name) == "" {
			return "", 0, errors.New("route: invalid account names")
		}
		byName[a.Name] = a
	}

	seen := make(map[string]bool, len(allowed))
	for _, candidate := range allowed {
		if seen[candidate] || strings.TrimSpace(candidate) == "" {
			return "", 0, errors.New("route: invalid allowlist")
		}
		seen[candidate] = true
		if pin != "" && candidate != pin {
			continue
		}
		a, ok := byName[candidate]
		if !ok || a.State != "in" || !matches(a.Agent) {
			continue
		}
		left := routeRemaining(a.Limits, now)
		if left > remaining && (pin != "" || left > 5) {
			name, remaining = candidate, left
		}
	}
	if name == "" {
		return "", 0, errors.New("route: no eligible account")
	}
	return name, remaining, nil
}

func routeRemaining(limits []Limit, now time.Time) float64 {
	if len(limits) == 0 {
		return 0
	}
	left := 100.0
	for _, l := range limits {
		// The positive range check also excludes NaN and both infinities.
		if !(l.Used >= 0 && l.Used < 100) {
			return 0
		}
		if reset, err := time.Parse(time.RFC3339, l.Resets); err == nil && !reset.After(now) {
			return 0
		}
		left = min(left, 100-l.Used)
	}
	return left
}
