package tui

import (
	"fmt"
	"slices"
	"strings"
)

// Each metric has its own coverage. Zero is indistinguishable from an
// unreported value in archive metadata, so never price it as free.
type estimateSample struct {
	sessions        int
	seconds, tokens []int64
	usd             []float64
}

func estimateRole(r record) string {
	if m := teamOrder.FindStringSubmatch(r.Order); m != nil {
		if m[2] == "" {
			return "plan"
		}
		if m[4] != "" {
			return "review"
		}
	}
	return archivedRole(r)
}

func (s Snapshot) estimate(agent, role, model string) estimateSample {
	var sample estimateSample
	agent = normalizeProvider(agent)
	seen := map[string]bool{}
	for _, a := range s.Active {
		seen[a.ID] = true
	}
	for _, r := range s.PendingReviews {
		seen[r.SessionID] = true
	}
	for _, r := range s.History.Records {
		if r.ID == "" || seen[r.ID] || normalizeProvider(r.Agent) != agent {
			continue
		}
		seen[r.ID] = true
		if r.State != "completed" && r.State != "done" && r.State != "merged" || r.Decision == "rejected" || model != "" && model != "default" && r.Model != model {
			continue
		}
		if event, ok := s.History.events.terminal[r.Order]; ok && event.session == r.ID && (event.failed || event.rejected) {
			continue
		}
		if estimateRole(r) != role {
			continue
		}
		sample.sessions++
		if r.Seconds > 0 {
			sample.seconds = append(sample.seconds, r.Seconds)
		}
		if r.ReportedTokens > 0 {
			sample.tokens = append(sample.tokens, r.ReportedTokens)
		}
		if isValidPositiveFloat(r.ReportedUSD) {
			sample.usd = append(sample.usd, r.ReportedUSD)
		}
		if sample.sessions == 20 {
			break
		}
	}
	return sample
}

func estimateMedian(v []int64) int64 {
	slices.Sort(v)
	a, b := v[(len(v)-1)/2], v[len(v)/2]
	return a + (b-a)/2
}
func (s estimateSample) label() string {
	if s.sessions < 3 {
		return fmt.Sprintf(tr("样本不足 %d/3", "Too few samples %d/3"), s.sessions)
	}
	var parts []string
	add := func(value string, n int) { parts = append(parts, fmt.Sprintf("%s (%d/%d)", value, n, s.sessions)) }
	d, t, c := "—", "—", "—"
	if len(s.seconds) >= 3 {
		d = durationLabel(estimateMedian(s.seconds))
	}
	if len(s.tokens) >= 3 {
		t = formatUsageTokens(estimateMedian(s.tokens), true)
	}
	if n := len(s.usd); n >= 3 {
		slices.Sort(s.usd)
		c = fmt.Sprintf("%.4f", s.usd[(n-1)/2]/2+s.usd[n/2]/2)
	}
	add(tr("耗时 ", "Time ")+d, len(s.seconds))
	add("Token "+t, len(s.tokens))
	add("USD "+c, len(s.usd))
	return strings.Join(parts, " · ")
}
