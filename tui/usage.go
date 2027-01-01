package tui

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type usageSession struct {
	started         time.Time
	archivedTokens  int64
	provider        string
	durationSeconds int64

	costUSD        float64
	hasSessionCost bool
	eventCostInc   float64
	eventCostCum   float64
	hasEventCost   bool

	eventTokensInc int64
	eventTokensCum int64
	hasEventTokens bool

	extraCostUSD   float64
	hasExtraCost   bool
	extraTokens    int64
	hasExtraTokens bool
}

func (u usageSession) finalCost() (float64, bool) {
	if u.hasSessionCost && isValidPositiveFloat(u.costUSD) {
		return u.costUSD, true
	}
	if u.hasEventCost {
		v := max(u.eventCostCum, u.eventCostInc)
		if isValidPositiveFloat(v) {
			return v, true
		}
	}
	if u.hasExtraCost && isValidPositiveFloat(u.extraCostUSD) {
		return u.extraCostUSD, true
	}
	return 0, false
}

func (u usageSession) finalTokens() (int64, bool) {
	if u.archivedTokens > 0 {
		return u.archivedTokens, true
	}
	if u.hasEventTokens {
		v := max(u.eventTokensCum, u.eventTokensInc)
		if v > 0 {
			return v, true
		}
	}
	if u.hasExtraTokens && u.extraTokens > 0 {
		return u.extraTokens, true
	}
	return 0, false
}

type providerUsage struct {
	provider        string
	sessions        int
	durationSeconds int64
	tokens          int64
	reportedTokens  int
	costUSD         float64
	reportedCost    int
}

type usageSummary struct {
	providers            []providerUsage
	total                providerUsage
	snapshotCostFallback bool
}

type usageEventKey struct {
	atNano int64
	label  string
	body   string
}

type parsedUsage struct {
	costInc   float64
	costCum   float64
	hasCost   bool
	tokensInc int64
	tokensCum int64
	hasTokens bool
}

var (
	usageDollarCostRe  = regexp.MustCompile(`(?i)(?:^|[\s(,;·•|])\$(\d[\d,]*(?:\.\d+)?)`)
	usageNamedCostRe   = regexp.MustCompile(`(?i)\b(total_cost_usd|cost_usd|cost)\s*[:=]\s*\$?(\d[\d,]*(?:\.\d+)?)`)
	usageTotalTokKVRe  = regexp.MustCompile(`(?i)\b(total_tokens|tokens?)\s*[:=]\s*(\d[\d,]*(?:\.\d+)?)\s*([kmb])?\b`)
	usageTotalTokSufRe = regexp.MustCompile(`(?i)(?:^|[\s(,;·•|])(\d[\d,]*(?:\.\d+)?)\s*([kmb])?\s+(?:tokens?|toks?)\b`)
	usageInTokKVRe     = regexp.MustCompile(`(?i)\b(?:tokens?_?in|input_?tokens?|prompt_?tokens?|in)\s*[:=]\s*(\d[\d,]*(?:\.\d+)?)\s*([kmb])?\b`)
	usageOutTokKVRe    = regexp.MustCompile(`(?i)\b(?:tokens?_?out|output_?tokens?|completion_?tokens?|out)\s*[:=]\s*(\d[\d,]*(?:\.\d+)?)\s*([kmb])?\b`)
	usageInTokSufRe    = regexp.MustCompile(`(?i)(?:^|[\s(,;/·•|])(\d[\d,]*(?:\.\d+)?)\s*([kmb])?\s+(?:in|input)\b`)
	usageOutTokSufRe   = regexp.MustCompile(`(?i)(?:^|[\s(,;/·•|])(\d[\d,]*(?:\.\d+)?)\s*([kmb])?\s+(?:out|output)\b`)
)

// usageLines renders a deduplicated per-provider usage summary fitted to width.
func usageLines(s Snapshot, width int) []string {
	if width <= 0 {
		return nil
	}
	summary := aggregateUsage(s)
	var out []string
	appendLines := func(lines ...string) {
		for _, line := range lines {
			out = append(out, fitUsageLine(line, width)...)
		}
	}

	appendLines(wrapStyledLine(tr("Agent · 实际用量统计  F10 趋势", "Agent · Actual usage  F10 Trends"), titleStyle, width)...)

	if len(summary.providers) == 0 {
		if summary.snapshotCostFallback {
			appendLines(wrapStyledLine(tr("暂无会话明细", "No session records"), muted, width)...)
			costPart := tr("快照总费用 ", "Snapshot cost ") + costStyle.Render(formatUsageCost(summary.total.costUSD, true))
			tokPart := "Tokens " + muted.Render(usageUnreportedLabel())
			appendLines(renderMetricPair("", costPart, tokPart, width)...)
			return out
		}
		appendLines(wrapStyledLine(tr("暂无会话用量记录", "No session usage yet"), muted, width)...)
		return out
	}

	if table := renderUsageTable(summary, width); len(table) > 0 {
		appendLines(table...)
	} else {
		appendLines(renderUsageNarrow(summary, width)...)
	}

	appendLines(wrapStyledLine(coverage(summary.total), muted, width)...)
	if note := usageFootnote(summary); note != "" {
		appendLines(wrapStyledLine(note, muted, width)...)
	}
	return out
}

func usageSessions(s Snapshot) []*usageSession {
	fallbackProvider := map[string]string{}
	stageExtras := map[string][]map[string]json.RawMessage{}
	for _, o := range s.Orders {
		for _, st := range o.Stages {
			sid := strings.TrimSpace(st.SessionID)
			if sid == "" {
				continue
			}
			if p := normalizeProvider(st.Provider); p != "" && fallbackProvider[sid] == "" {
				fallbackProvider[sid] = p
			}
			if len(st.Extra) > 0 {
				stageExtras[sid] = append(stageExtras[sid], st.Extra)
			}
		}
	}
	for _, pr := range s.PendingReviews {
		sid := strings.TrimSpace(pr.SessionID)
		if sid == "" {
			continue
		}
		if p := normalizeProvider(pr.Provider); p != "" && fallbackProvider[sid] == "" {
			fallbackProvider[sid] = p
		}
	}

	sessions := map[string]*usageSession{}
	var order []string
	anonSeq := 0
	upsert := func(rawID, rawProvider string, duration int64, costUSD float64, tokens int64) *usageSession {
		id := strings.TrimSpace(rawID)
		key := id
		if key == "" {
			anonSeq++
			key = fmt.Sprintf("\x00anon:%d", anonSeq)
		}
		u, ok := sessions[key]
		if !ok {
			u = &usageSession{}
			sessions[key] = u
			order = append(order, key)
		}
		if u.provider == "" {
			if p := normalizeProvider(rawProvider); p != "" {
				u.provider = p
			}
		}
		u.archivedTokens = max(u.archivedTokens, tokens)
		if duration > u.durationSeconds {
			u.durationSeconds = duration
		}
		if isValidPositiveFloat(costUSD) {
			if !u.hasSessionCost || costUSD > u.costUSD {
				u.costUSD = costUSD
				u.hasSessionCost = true
			}
		}
		return u
	}
	addRecord := func(id string, rec record) {
		u := upsert(id, rec.Agent, rec.Seconds, rec.ReportedUSD, rec.ReportedTokens)
		if u.started.IsZero() {
			u.started = rec.Started
		}
	}

	for _, sess := range s.Active {
		upsert(sess.ID, sess.Provider, sess.DurationSeconds, sess.TotalCostUSD, 0)
	}
	for _, sess := range s.Recent {
		upsert(sess.ID, sess.Provider, sess.DurationSeconds, sess.TotalCostUSD, 0)
	}
	for _, sess := range s.Sessions {
		upsert(sess.ID, sess.Provider, sess.DurationSeconds, sess.TotalCostUSD, 0)
	}
	for _, rec := range s.History.Records {
		addRecord(rec.ID, rec)
	}
	if len(s.History.Index) > 0 {
		keys := make([]string, 0, len(s.History.Index))
		for k := range s.History.Index {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			rec := s.History.Index[k]
			id := strings.TrimSpace(rec.ID)
			if id == "" {
				id = strings.TrimSpace(k)
			}
			if id == "" {
				continue
			}
			addRecord(id, rec)
		}
	}

	seenEvents := map[string]map[usageEventKey]bool{}
	applyEvent := func(sid string, at time.Time, label, category, body string) {
		sid = strings.TrimSpace(sid)
		if sid == "" {
			return
		}
		u, ok := sessions[sid]
		if !ok {
			return
		}
		if !isUsageEventLabel(label, category) {
			return
		}
		key := usageEventKey{
			atNano: at.UTC().UnixNano(),
			label:  strings.ToLower(strings.TrimSpace(label)),
			body:   strings.TrimSpace(body),
		}
		if seenEvents[sid] == nil {
			seenEvents[sid] = map[usageEventKey]bool{}
		}
		if seenEvents[sid][key] {
			return
		}
		seenEvents[sid][key] = true

		parsed := parseUsageEvent(label, body)
		if parsed.hasCost {
			u.hasEventCost = true
			if parsed.costCum > u.eventCostCum {
				u.eventCostCum = parsed.costCum
			}
			u.eventCostInc += parsed.costInc
		}
		if parsed.hasTokens {
			u.hasEventTokens = true
			if parsed.tokensCum > u.eventTokensCum {
				u.eventTokensCum = parsed.tokensCum
			}
			u.eventTokensInc += parsed.tokensInc
		}
	}

	if len(s.EventsBySession) > 0 {
		sids := make([]string, 0, len(s.EventsBySession))
		for sid := range s.EventsBySession {
			sids = append(sids, sid)
		}
		sort.Strings(sids)
		for _, sid := range sids {
			for _, ev := range s.EventsBySession[sid] {
				applyEvent(sid, ev.At, ev.Label, string(ev.Category), ev.Body)
			}
		}
	}
	for _, ev := range s.FeedEvents {
		applyEvent(ev.SessionID, ev.At, ev.Label, ev.Category, ev.Body)
	}

	for _, key := range order {
		u := sessions[key]
		if strings.HasPrefix(key, "\x00anon:") {
			continue
		}
		if u.provider == "" {
			u.provider = fallbackProvider[key]
		}
		for _, extra := range stageExtras[key] {
			parsed := parseUsageExtra(extra)
			if parsed.hasCost {
				v := max(parsed.costCum, parsed.costInc)
				if isValidPositiveFloat(v) && v > u.extraCostUSD {
					u.extraCostUSD = v
					u.hasExtraCost = true
				}
			}
			if parsed.hasTokens {
				v := max(parsed.tokensCum, parsed.tokensInc)
				if v > u.extraTokens {
					u.extraTokens = v
					u.hasExtraTokens = true
				}
			}
		}
	}

	out := make([]*usageSession, 0, len(order))
	for _, key := range order {
		out = append(out, sessions[key])
	}
	return out
}

func aggregateUsage(s Snapshot) usageSummary {
	byProvider := map[string]*providerUsage{}
	for _, u := range usageSessions(s) {
		p, ok := byProvider[u.provider]
		if !ok {
			p = &providerUsage{provider: u.provider}
			byProvider[u.provider] = p
		}
		p.sessions++
		p.durationSeconds += u.durationSeconds
		if tok, ok := u.finalTokens(); ok {
			p.tokens += tok
			p.reportedTokens++
		}
		if cost, ok := u.finalCost(); ok {
			p.costUSD += cost
			p.reportedCost++
		}
	}

	summary := usageSummary{
		providers: make([]providerUsage, 0, len(byProvider)),
	}
	for _, p := range byProvider {
		summary.providers = append(summary.providers, *p)
		summary.total.sessions += p.sessions
		summary.total.durationSeconds += p.durationSeconds
		summary.total.tokens += p.tokens
		summary.total.reportedTokens += p.reportedTokens
		summary.total.costUSD += p.costUSD
		summary.total.reportedCost += p.reportedCost
	}

	sort.Slice(summary.providers, func(i, j int) bool {
		a, b := summary.providers[i], summary.providers[j]
		if (a.provider == "") != (b.provider == "") {
			return a.provider != ""
		}
		if a.sessions != b.sessions {
			return a.sessions > b.sessions
		}
		if math.Abs(a.costUSD-b.costUSD) > 1e-9 {
			return a.costUSD > b.costUSD
		}
		if a.durationSeconds != b.durationSeconds {
			return a.durationSeconds > b.durationSeconds
		}
		if a.tokens != b.tokens {
			return a.tokens > b.tokens
		}
		return a.provider < b.provider
	})

	if summary.total.reportedCost == 0 && isValidPositiveFloat(s.TotalCostUSD) {
		summary.total.costUSD = s.TotalCostUSD
		summary.snapshotCostFallback = true
	}

	return summary
}

func normalizeProvider(raw string) string {
	return strings.ToLower(one(raw))
}

func isValidPositiveFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func isUsageEventLabel(label, category string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "cost", "usage", "token", "tokens", "billing", "result", "turn.completed":
		return true
	}
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "cost", "usage", "tokens", "billing":
		return true
	}
	return false
}

func parseUsageEvent(label, body string) parsedUsage {
	body = strings.TrimSpace(body)
	if body == "" {
		return parsedUsage{}
	}
	l := strings.ToLower(strings.TrimSpace(label))
	isResult := l == "result"
	if strings.HasPrefix(body, "{") {
		var raw map[string]json.RawMessage
		if json.Unmarshal([]byte(body), &raw) == nil {
			return parseUsageMap(raw, isResult)
		}
	}
	// Never regex-scrape freeform prose from generic "result" or "turn.completed" events.
	if isResult || l == "turn.completed" {
		return parsedUsage{}
	}
	return parseUsageText(body)
}

func parseUsageExtra(extra map[string]json.RawMessage) parsedUsage {
	filtered := map[string]json.RawMessage{}
	for _, k := range []string{
		"usage", "usageMetadata", "usage_metadata", "metrics",
		"cost_usd", "total_cost_usd", "cost", "usd",
		"tokens", "total_tokens", "totalTokenCount",
		"tokens_in", "tokens_out",
		"input_tokens", "output_tokens",
		"prompt_tokens", "completion_tokens",
		"promptTokenCount", "candidatesTokenCount",
		"cache_read_input_tokens", "cache_creation_input_tokens",
	} {
		if v, ok := extra[k]; ok {
			filtered[k] = v
		}
	}
	if len(filtered) == 0 {
		return parsedUsage{}
	}
	return parseUsageMap(filtered, true)
}

func parseUsageMap(m map[string]json.RawMessage, forceCumulative bool) parsedUsage {
	var out parsedUsage
	merge := func(sub parsedUsage) {
		if sub.hasCost {
			out.hasCost = true
			if sub.costCum > out.costCum {
				out.costCum = sub.costCum
			}
			if sub.costInc > out.costInc {
				out.costInc = sub.costInc
			}
		}
		if sub.hasTokens {
			out.hasTokens = true
			if sub.tokensCum > out.tokensCum {
				out.tokensCum = sub.tokensCum
			}
			if sub.tokensInc > out.tokensInc {
				out.tokensInc = sub.tokensInc
			}
		}
	}

	// Cumulative cost keys.
	if v, ok := jsonPositiveFloat(m["total_cost_usd"]); ok {
		out.hasCost = true
		if v > out.costCum {
			out.costCum = v
		}
	}
	// Per-event cost keys.
	for _, k := range []string{"cost_usd", "cost", "usd"} {
		if v, ok := jsonPositiveFloat(m[k]); ok {
			out.hasCost = true
			if forceCumulative {
				if v > out.costCum {
					out.costCum = v
				}
			} else if v > out.costInc {
				out.costInc = v
			}
			break
		}
	}

	// Explicit total token keys.
	for _, k := range []string{"total_tokens", "totalTokenCount", "tokens"} {
		if v, ok := jsonPositiveInt64(m[k]); ok {
			out.hasTokens = true
			if forceCumulative || k != "tokens" {
				if v > out.tokensCum {
					out.tokensCum = v
				}
			} else if v > out.tokensInc {
				out.tokensInc = v
			}
			break
		}
	}

	// Split token keys (only when no explicit total was present on this object).
	if !out.hasTokens {
		inTok := firstJSONInt64(m, "tokens_in", "input_tokens", "prompt_tokens", "promptTokenCount")
		outTok := firstJSONInt64(m, "tokens_out", "output_tokens", "completion_tokens", "candidatesTokenCount")
		// Anthropic cache tokens are additive to input_tokens; OpenAI/Codex cached_input_tokens is already included in input_tokens.
		cacheRead, _ := jsonPositiveInt64(m["cache_read_input_tokens"])
		cacheCreate, _ := jsonPositiveInt64(m["cache_creation_input_tokens"])
		sum := inTok + outTok + cacheRead + cacheCreate
		if sum > 0 {
			out.hasTokens = true
			if forceCumulative {
				if sum > out.tokensCum {
					out.tokensCum = sum
				}
			} else if sum > out.tokensInc {
				out.tokensInc = sum
			}
		}
	}

	// Nested usage containers (ignore non-object values like string "result").
	for _, k := range []string{"usage", "usageMetadata", "usage_metadata", "metrics", "result", "payload"} {
		raw, ok := m[k]
		if !ok || len(raw) == 0 {
			continue
		}
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw, &nested) == nil && len(nested) > 0 {
			merge(parseUsageMap(nested, forceCumulative || k == "result"))
		}
	}
	if out.costCum > 0 {
		out.costInc = 0
	}
	if out.tokensCum > 0 {
		out.tokensInc = 0
	}
	return out
}

func firstJSONInt64(m map[string]json.RawMessage, keys ...string) int64 {
	for _, k := range keys {
		if v, ok := jsonPositiveInt64(m[k]); ok {
			return v
		}
	}
	return 0
}

func jsonPositiveFloat(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var v float64
	if json.Unmarshal(raw, &v) != nil || !isValidPositiveFloat(v) {
		return 0, false
	}
	return v, true
}

func jsonPositiveInt64(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var i int64
	if json.Unmarshal(raw, &i) == nil {
		if i > 0 {
			return i, true
		}
		return 0, false
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil && isValidPositiveFloat(f) && f <= float64(math.MaxInt64) {
		v := int64(math.Round(f))
		if v > 0 {
			return v, true
		}
	}
	return 0, false
}

func parseUsageText(body string) parsedUsage {
	var out parsedUsage

	if m := usageNamedCostRe.FindStringSubmatch(body); len(m) == 3 {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64); err == nil && isValidPositiveFloat(v) {
			out.hasCost = true
			if strings.EqualFold(m[1], "total_cost_usd") {
				out.costCum = v
			} else {
				out.costInc = v
			}
		}
	} else if m := usageDollarCostRe.FindStringSubmatch(body); len(m) == 2 {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64); err == nil && isValidPositiveFloat(v) {
			out.hasCost = true
			out.costInc = v
		}
	}

	if m := usageTotalTokKVRe.FindStringSubmatch(body); len(m) == 4 {
		if v, ok := parseTokenNumber(m[2], m[3]); ok {
			out.hasTokens = true
			if strings.EqualFold(m[1], "total_tokens") {
				out.tokensCum = v
			} else {
				out.tokensInc = v
			}
		}
	} else if m := usageTotalTokSufRe.FindStringSubmatch(body); len(m) == 3 {
		if v, ok := parseTokenNumber(m[1], m[2]); ok {
			out.hasTokens = true
			out.tokensInc = v
		}
	}

	if !out.hasTokens {
		var inTok, outTok int64
		if m := usageInTokKVRe.FindStringSubmatch(body); len(m) == 3 {
			inTok, _ = parseTokenNumber(m[1], m[2])
		} else if m := usageInTokSufRe.FindStringSubmatch(body); len(m) == 3 {
			inTok, _ = parseTokenNumber(m[1], m[2])
		}
		if m := usageOutTokKVRe.FindStringSubmatch(body); len(m) == 3 {
			outTok, _ = parseTokenNumber(m[1], m[2])
		} else if m := usageOutTokSufRe.FindStringSubmatch(body); len(m) == 3 {
			outTok, _ = parseTokenNumber(m[1], m[2])
		}
		if sum := inTok + outTok; sum > 0 {
			out.hasTokens = true
			out.tokensInc = sum
		}
	}

	return out
}

func parseTokenNumber(numStr, unit string) (int64, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(numStr), ",", "")
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || !isValidPositiveFloat(f) {
		return 0, false
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "k":
		f *= 1_000
	case "m":
		f *= 1_000_000
	case "b":
		f *= 1_000_000_000
	}
	if f > float64(math.MaxInt64) {
		return 0, false
	}
	v := int64(math.Round(f))
	if v <= 0 {
		return 0, false
	}
	return v, true
}

func usageUnreportedLabel() string {
	return tr("未上报", "unreported")
}

func formatUsageTokens(n int64, reported bool) string {
	if !reported || n <= 0 {
		return usageUnreportedLabel()
	}
	switch {
	case n < 1_000:
		return strconv.FormatInt(n, 10)
	case n < 999_950:
		return trimPointZero(fmt.Sprintf("%.1f", float64(n)/1_000)) + "k"
	case n < 999_950_000:
		return trimPointZero(fmt.Sprintf("%.1f", float64(n)/1_000_000)) + "M"
	default:
		return trimPointZero(fmt.Sprintf("%.1f", float64(n)/1_000_000_000)) + "B"
	}
}

func trimPointZero(s string) string {
	return strings.TrimSuffix(s, ".0")
}

func formatUsageCost(usd float64, reported bool) string {
	if !reported || !isValidPositiveFloat(usd) {
		return usageUnreportedLabel()
	}
	if usd < 0.0001 {
		return "<$0.0001"
	}
	if usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}

func providerDisplayName(provider string) string {
	if provider == "" {
		return tr("未知", "unknown")
	}
	return provider
}

type usageRowCells struct {
	provider       string
	unknown        bool
	isTotal        bool
	sessions       string
	duration       string
	tokens         string
	tokensReported bool
	cost           string
	costReported   bool
}

func buildUsageRows(summary usageSummary) []usageRowCells {
	rows := make([]usageRowCells, 0, len(summary.providers)+1)
	for _, p := range summary.providers {
		tokRep := p.reportedTokens > 0 && p.tokens > 0
		costRep := p.reportedCost > 0 && isValidPositiveFloat(p.costUSD)
		rows = append(rows, usageRowCells{
			provider:       providerDisplayName(p.provider),
			unknown:        p.provider == "",
			sessions:       strconv.Itoa(p.sessions),
			duration:       durationLabel(p.durationSeconds),
			tokens:         formatUsageTokens(p.tokens, tokRep),
			tokensReported: tokRep,
			cost:           formatUsageCost(p.costUSD, costRep),
			costReported:   costRep,
		})
	}
	totalTokRep := summary.total.reportedTokens > 0 && summary.total.tokens > 0
	totalCostRep := (summary.total.reportedCost > 0 || summary.snapshotCostFallback) && isValidPositiveFloat(summary.total.costUSD)
	rows = append(rows, usageRowCells{
		provider:       tr("合计", "Total"),
		isTotal:        true,
		sessions:       strconv.Itoa(summary.total.sessions),
		duration:       durationLabel(summary.total.durationSeconds),
		tokens:         formatUsageTokens(summary.total.tokens, totalTokRep),
		tokensReported: totalTokRep,
		cost:           formatUsageCost(summary.total.costUSD, totalCostRep),
		costReported:   totalCostRep,
	})
	return rows
}

func renderUsageTable(summary usageSummary, width int) []string {
	rows := buildUsageRows(summary)
	headerCandidates := [][5]string{
		{"Provider", tr("会话", "Sessions"), tr("耗时", "Duration"), "Tokens", tr("费用(USD)", "Cost (USD)")},
		{"Provider", tr("会话", "Sess"), tr("耗时", "Time"), "Tokens", tr("费用", "USD")},
	}
	const gap = 2
	const minProviderW = 8

	for _, headers := range headerCandidates {
		var colW [5]int
		for c := 0; c < 5; c++ {
			colW[c] = ansi.StringWidth(headers[c])
		}
		for _, r := range rows {
			colW[0] = max(colW[0], ansi.StringWidth(r.provider))
			colW[1] = max(colW[1], ansi.StringWidth(r.sessions))
			colW[2] = max(colW[2], ansi.StringWidth(r.duration))
			colW[3] = max(colW[3], ansi.StringWidth(r.tokens))
			colW[4] = max(colW[4], ansi.StringWidth(r.cost))
		}
		fixedW := colW[1] + colW[2] + colW[3] + colW[4] + 4*gap
		availProvider := width - fixedW
		if availProvider < max(minProviderW, ansi.StringWidth(headers[0])) {
			continue
		}
		colW[0] = min(colW[0], availProvider)
		tableW := colW[0] + fixedW
		sep := strings.Repeat(" ", gap)
		rule := muted.Render(strings.Repeat("─", tableW))

		lines := make([]string, 0, len(rows)+3)
		headerLine := strings.Join([]string{
			alignCellLeft(headers[0], colW[0], blue),
			alignCellRight(headers[1], colW[1], blue),
			alignCellRight(headers[2], colW[2], blue),
			alignCellRight(headers[3], colW[3], blue),
			alignCellRight(headers[4], colW[4], blue),
		}, sep)
		lines = append(lines, headerLine, rule)

		for _, r := range rows {
			if r.isTotal {
				lines = append(lines, rule)
			}
			provStyle := lipgloss.NewStyle()
			if r.isTotal {
				provStyle = sectionStyle
			} else if r.unknown {
				provStyle = muted
			}
			tokStyle := lipgloss.NewStyle()
			if !r.tokensReported {
				tokStyle = muted
			}
			cStyle := costStyle
			if !r.costReported {
				cStyle = muted
			}
			rowLine := strings.Join([]string{
				alignCellLeft(r.provider, colW[0], provStyle),
				alignCellRight(r.sessions, colW[1], lipgloss.NewStyle()),
				alignCellRight(r.duration, colW[2], lipgloss.NewStyle()),
				alignCellRight(r.tokens, colW[3], tokStyle),
				alignCellRight(r.cost, colW[4], cStyle),
			}, sep)
			lines = append(lines, rowLine)
		}
		return lines
	}
	return nil
}

func renderUsageNarrow(summary usageSummary, width int) []string {
	rows := buildUsageRows(summary)
	indent := "  "
	if width < 16 {
		indent = ""
	}
	rule := muted.Render(strings.Repeat("─", width))
	lines := []string{rule}

	for _, r := range rows {
		if r.isTotal {
			lines = append(lines, rule)
		}
		headStyle := blue
		if r.isTotal {
			headStyle = sectionStyle
		} else if r.unknown {
			headStyle = muted
		}
		lines = append(lines, wrapStyledLine(r.provider, headStyle, width)...)

		sessPart := tr("会话 ", "Sessions ") + r.sessions
		durPart := tr("耗时 ", "Duration ") + r.duration
		lines = append(lines, renderMetricPair(indent, sessPart, durPart, width)...)

		tokVal := r.tokens
		if !r.tokensReported {
			tokVal = muted.Render(tokVal)
		}
		costVal := costStyle.Render(r.cost)
		if !r.costReported {
			costVal = muted.Render(r.cost)
		}
		tokPart := "Tokens " + tokVal
		costPart := tr("费用 ", "Cost ") + costVal
		lines = append(lines, renderMetricPair(indent, tokPart, costPart, width)...)
	}
	return lines
}

func renderMetricPair(indent, left, right string, width int) []string {
	combined := indent + left + " · " + right
	if ansi.StringWidth(combined) <= width {
		return []string{combined}
	}
	var out []string
	out = append(out, fitUsageLine(indent+left, width)...)
	out = append(out, fitUsageLine(indent+right, width)...)
	return out
}

func usageFootnote(summary usageSummary) string {
	if summary.snapshotCostFallback {
		return tr(
			"注：仅快照总费用已上报，未拆分到各 provider",
			"Note: Snapshot reported total cost without per-provider breakdown",
		)
	}
	partialCost := summary.total.reportedCost > 0 && summary.total.reportedCost < summary.total.sessions
	partialTokens := summary.total.reportedTokens > 0 && summary.total.reportedTokens < summary.total.sessions
	if partialCost || partialTokens {
		return tr(
			"注：部分会话未上报费用或 tokens，合计仅统计已上报会话",
			"Note: Some sessions omitted cost or tokens; totals cover reported sessions only",
		)
	}
	return ""
}

func alignCellLeft(text string, width int, style lipgloss.Style) string {
	text = ansi.Truncate(text, width, "…")
	pad := max(0, width-ansi.StringWidth(text))
	return style.Render(text) + strings.Repeat(" ", pad)
}

func alignCellRight(text string, width int, style lipgloss.Style) string {
	text = ansi.Truncate(text, width, "…")
	pad := max(0, width-ansi.StringWidth(text))
	return strings.Repeat(" ", pad) + style.Render(text)
}

func wrapStyledLine(text string, style lipgloss.Style, width int) []string {
	wrapped := wrapUsagePlain(text, width)
	out := make([]string, 0, len(wrapped))
	for _, line := range wrapped {
		out = append(out, fitUsageLine(style.Render(line), width)...)
	}
	return out
}

func wrapUsagePlain(text string, width int) []string {
	if width <= 0 {
		return nil
	}
	text = one(text)
	if text == "" {
		return []string{""}
	}
	if ansi.StringWidth(text) <= width {
		return []string{text}
	}
	words := strings.Fields(text)
	var lines []string
	var cur strings.Builder
	curW := 0
	flush := func() {
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
			cur.Reset()
			curW = 0
		}
	}
	for _, word := range words {
		ww := ansi.StringWidth(word)
		if ww > width {
			flush()
			segs := reportWrap(word, width)
			if len(segs) > 1 {
				lines = append(lines, segs[:len(segs)-1]...)
			}
			if len(segs) > 0 {
				last := segs[len(segs)-1]
				cur.WriteString(last)
				curW = ansi.StringWidth(last)
			}
			continue
		}
		if curW == 0 {
			cur.WriteString(word)
			curW = ww
			continue
		}
		if curW+1+ww <= width {
			cur.WriteByte(' ')
			cur.WriteString(word)
			curW += 1 + ww
			continue
		}
		flush()
		cur.WriteString(word)
		curW = ww
	}
	flush()
	return lines
}

func fitUsageLine(line string, width int) []string {
	if width <= 0 {
		return nil
	}
	if !strings.Contains(line, "\n") && ansi.StringWidth(line) <= width {
		return []string{line}
	}
	return reportWrap(line, width)
}
