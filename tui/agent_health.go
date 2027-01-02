package tui

import (
	"slices"
	"strings"
)

type healthStats struct {
	Score, Success, Failed, Blocked, Unknown, Stalled int
	MedianSeconds                                     int64
}

func agentHealth(history archive, agent string) healthStats {
	const limit = 20
	stats := healthStats{Score: -1}
	seen := make(map[string]bool, limit)
	durations := make([]int64, 0, limit)

	// loadArchive publishes Records newest first, with Index as a lookup mirror.
	for _, r := range history.Records {
		if r.ID == "" || seen[r.ID] || !strings.EqualFold(r.Agent, agent) {
			continue
		}
		seen[r.ID] = true
		if r.Seconds > 0 {
			durations = append(durations, r.Seconds)
		}
		if r.State == "stuck" {
			stats.Stalled++
		}

		// Retries share an order. Only the matching session owns its terminal event.
		event, ok := history.events.terminal[r.Order]
		matched := ok && event.session == r.ID
		switch {
		case history.events.delivery(r.Order, r.ID, r.Index) != noDeliveryOutcome || r.Decision == "rejected" || (matched && event.rejected):
			stats.Unknown++
		case !isActiveStatus(r.State) && blockedWriteReport(r):
			stats.Blocked++
		case matched:
			if event.failed {
				stats.Failed++
			} else {
				stats.Success++
			}
		case r.State == "completed" || r.State == "done":
			stats.Success++
		case r.State == "failed":
			stats.Failed++
		default:
			stats.Unknown++
		}
		if len(seen) == limit {
			break
		}
	}

	if known := stats.known(); known > 0 {
		stats.Score = 100 * stats.Success / known
	}
	if n := len(durations); n > 0 {
		slices.Sort(durations)
		lo, hi := durations[(n-1)/2], durations[n/2]
		stats.MedianSeconds = lo + (hi-lo)/2
	}
	return stats
}

func (s healthStats) known() int { return s.Success + s.Failed + s.Blocked }
