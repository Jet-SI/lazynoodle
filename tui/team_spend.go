package tui

import "strings"

func teamSpend(planID string, history archive) (usd float64, reported, sessions int) {
	if planID == "" {
		return 0, 0, 0
	}

	prefix := planID + "-"
	// Keep first-seen order for stable sums. Anonymous records each get a slot.
	byID := make(map[string]int)
	var costs []float64
	for _, r := range history.Records {
		if r.Order != planID && !strings.HasPrefix(r.Order, prefix) {
			continue
		}
		i, seen := byID[r.ID]
		if !seen {
			i = len(costs)
			costs = append(costs, 0)
			if r.ID != "" {
				byID[r.ID] = i
			}
		}
		if isValidPositiveFloat(r.ReportedUSD) && r.ReportedUSD > costs[i] {
			costs[i] = r.ReportedUSD
		}
	}

	for _, cost := range costs {
		if cost > 0 {
			usd += cost
			reported++
		}
	}
	return usd, reported, len(costs)
}
