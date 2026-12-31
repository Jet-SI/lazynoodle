package tui

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

func TestUsageAggregationDeduplicationAndMerging(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	var s Snapshot
	// s1 appears across Active, Sessions, Recent, History.Records, and History.Index.
	// Provider is missing in Active/Sessions, duration is freshest in Active, cost is only in Sessions.
	s.Active = []Session{
		{ID: "s1", Provider: "", DurationSeconds: 95, ContextWindowUsagePct: 0.42},
		{ID: "s2", Provider: " Codex ", DurationSeconds: 60, TotalCostUSD: 0},
	}
	s.Recent = []Session{
		{ID: "s1", Provider: "Claude", DurationSeconds: 90, TotalCostUSD: 0},
		{ID: "s3", Provider: "claude", DurationSeconds: 30, TotalCostUSD: 0.45},
	}
	s.Sessions = []Session{
		{ID: " s1 ", Provider: "", DurationSeconds: 80, TotalCostUSD: 0.80},
		{ID: "s2", Provider: "codex", DurationSeconds: 50, TotalCostUSD: 0},
		{ID: "s4", Provider: "", DurationSeconds: 40, TotalCostUSD: 0},
	}
	s.History = archive{
		Records: []record{
			{ID: "s1", Agent: "claude", Seconds: 92},
			{ID: "s3", Agent: "claude", Seconds: 30},
			{ID: "s5", Agent: "codex", Seconds: 120},
		},
		Index: map[string]record{
			"s1": {ID: "s1", Agent: "claude", Seconds: 92},
			"s6": {Agent: "agy", Seconds: 45}, // ID empty in struct, keyed by map key
		},
	}
	// Stage provides fallback provider for s4; pending stage without SessionID must NOT be counted.
	s.Orders = []snapshot.Order{
		{
			ID: "ord-1",
			Stages: []snapshot.Stage{
				{SessionID: "s4", Provider: "agy", Status: "completed"},
				{SessionID: "", Provider: "claude", Status: "pending"},
			},
		},
	}
	s.PendingReviews = []loop.PendingReviewItem{
		{OrderID: "ord-1", SessionID: "s4", Provider: "agy"},
	}

	// Same event in both EventsBySession and FeedEvents (different timezone for same instant) must dedupe.
	s.EventsBySession = map[string][]EventLine{
		"s1": {
			{At: t0, Label: "cost", Body: `{"cost_usd":0.80,"tokens_in":1200,"tokens_out":300}`},
			// Non-usage event must never be scraped for tokens or cost.
			{At: t1, Label: "bash", Body: `passed 9999 tokens and $99.99 check`},
		},
		// Stray session not present in Active/Recent/Sessions/History must not fabricate a session.
		"ghost": {
			{At: t0, Label: "cost", Body: `{"cost_usd":5.00,"total_tokens":9000}`},
		},
	}
	s.FeedEvents = []FeedEvent{
		{SessionID: "s1", At: t0.In(time.FixedZone("CST", 8*3600)), Label: "cost", Body: `{"cost_usd":0.80,"tokens_in":1200,"tokens_out":300}`},
	}

	got := aggregateUsage(s)

	if got.total.sessions != 6 {
		t.Fatalf("total sessions = %d, want 6; providers=%+v", got.total.sessions, got.providers)
	}
	if got.total.durationSeconds != 95+30+60+120+40+45 {
		t.Fatalf("total duration = %d, want %d", got.total.durationSeconds, 95+30+60+120+40+45)
	}
	if got.total.tokens != 1500 || got.total.reportedTokens != 1 {
		t.Fatalf("total tokens = %d (reported=%d), want 1500 (reported=1)", got.total.tokens, got.total.reportedTokens)
	}
	if math.Abs(got.total.costUSD-1.25) > 1e-9 || got.total.reportedCost != 2 {
		t.Fatalf("total cost = %.6f (reported=%d), want 1.25 (reported=2)", got.total.costUSD, got.total.reportedCost)
	}

	byProv := map[string]providerUsage{}
	for _, p := range got.providers {
		byProv[p.provider] = p
	}
	if p := byProv["claude"]; p.sessions != 2 || p.durationSeconds != 125 || p.tokens != 1500 || math.Abs(p.costUSD-1.25) > 1e-9 || p.reportedCost != 2 {
		t.Fatalf("claude usage = %+v", p)
	}
	if p := byProv["codex"]; p.sessions != 2 || p.durationSeconds != 180 || p.reportedTokens != 0 || p.reportedCost != 0 {
		t.Fatalf("codex usage = %+v", p)
	}
	if p := byProv["agy"]; p.sessions != 2 || p.durationSeconds != 85 || p.reportedTokens != 0 || p.reportedCost != 0 {
		t.Fatalf("agy usage = %+v", p)
	}
}

func TestUsageEventParsingFormatsAndNoDoubleCount(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 11, 0, 0, 0, time.UTC)
	var s Snapshot
	s.Sessions = []Session{
		{ID: "claude-1", Provider: "claude", DurationSeconds: 50, TotalCostUSD: 0.20},
		{ID: "codex-1", Provider: "codex", DurationSeconds: 40},
		{ID: "gemini-1", Provider: "gemini", DurationSeconds: 30},
		{ID: "text-1", Provider: "custom", DurationSeconds: 20},
		{ID: "extra-1", Provider: "stageprov", DurationSeconds: 10},
		{ID: "zero-1", Provider: "silent", DurationSeconds: 15, TotalCostUSD: math.NaN()},
	}
	s.Orders = []snapshot.Order{
		{
			ID: "o1",
			Stages: []snapshot.Stage{
				{
					SessionID: "extra-1",
					Provider:  "stageprov",
					Extra: map[string]json.RawMessage{
						"usage":    json.RawMessage(`{"input_tokens":400,"output_tokens":100}`),
						"cost_usd": json.RawMessage(`0.0042`),
					},
				},
			},
		},
	}
	s.EventsBySession = map[string][]EventLine{
		// Claude: incremental turn + cumulative result with string "result" and Anthropic cache tokens.
		"claude-1": {
			{At: t0, Label: "cost", Body: `{"cost_usd":0.10,"tokens_in":600,"tokens_out":100}`},
			{At: t0.Add(time.Second), Label: "result", Body: `{"type":"result","result":"done","total_cost_usd":0.20,"usage":{"input_tokens":1000,"cache_creation_input_tokens":200,"cache_read_input_tokens":300,"output_tokens":150}}`},
		},
		// Codex: two turn.completed events; cached_input_tokens is already included in input_tokens.
		"codex-1": {
			{At: t0, Label: "turn.completed", Body: `{"type":"turn.completed","usage":{"input_tokens":10000,"cached_input_tokens":8000,"output_tokens":500}}`},
			{At: t0.Add(time.Second), Label: "turn.completed", Body: `{"type":"turn.completed","usage":{"input_tokens":2000,"cached_input_tokens":1000,"output_tokens":500}}`},
			// Prose result must be ignored.
			{At: t0.Add(2 * time.Second), Label: "result", Body: `Completed 5000 tokens refactor for $12.34`},
		},
		// Gemini: usageMetadata + cumulative events must take max, not sum.
		"gemini-1": {
			{At: t0, Label: "usage", Body: `{"usageMetadata":{"promptTokenCount":800,"candidatesTokenCount":200,"totalTokenCount":1000}}`},
			{At: t0.Add(time.Second), Label: "usage", Body: `{"usageMetadata":{"promptTokenCount":1500,"candidatesTokenCount":500,"totalTokenCount":2000}}`},
		},
		// Text-formatted cost events.
		"text-1": {
			{At: t0, Label: "cost", Body: `$0.12 (1.2k in / 300 out)`},
			{At: t0.Add(time.Second), Label: "cost", Body: `$0.08 · 500 tokens`},
		},
		// Explicit zero cost/tokens and duration text like "3min" must stay unreported, never fake tokens/zero.
		"zero-1": {
			{At: t0, Label: "cost", Body: `{"cost_usd":0,"tokens_in":0,"tokens_out":0}`},
			{At: t0.Add(time.Second), Label: "cost", Body: `$0.00 (0 tokens) in 3min`},
		},
	}

	got := aggregateUsage(s)
	byProv := map[string]providerUsage{}
	for _, p := range got.providers {
		byProv[p.provider] = p
	}

	if p := byProv["claude"]; p.tokens != 1650 || math.Abs(p.costUSD-0.20) > 1e-9 {
		t.Fatalf("claude = %+v, want tokens=1650 cost=0.20", p)
	}
	if p := byProv["codex"]; p.tokens != 13000 || p.reportedCost != 0 {
		t.Fatalf("codex = %+v, want tokens=13000 reportedCost=0", p)
	}
	if p := byProv["gemini"]; p.tokens != 2000 || p.reportedCost != 0 {
		t.Fatalf("gemini = %+v, want tokens=2000 reportedCost=0", p)
	}
	if p := byProv["custom"]; p.tokens != 2000 || math.Abs(p.costUSD-0.20) > 1e-9 {
		t.Fatalf("custom = %+v, want tokens=2000 cost=0.20", p)
	}
	if p := byProv["stageprov"]; p.tokens != 500 || math.Abs(p.costUSD-0.0042) > 1e-9 {
		t.Fatalf("stageprov = %+v, want tokens=500 cost=0.0042", p)
	}
	if p := byProv["silent"]; p.reportedTokens != 0 || p.reportedCost != 0 {
		t.Fatalf("silent = %+v, want unreported tokens and cost", p)
	}
}

func TestUsageUnreportedNeverShowsFakeZero(t *testing.T) {
	old := english
	defer SetEnglish(old)

	var s Snapshot
	s.Active = []Session{
		{ID: "a1", Provider: "codex", DurationSeconds: 75, TotalCostUSD: 0, ContextWindowUsagePct: 0.55},
		{ID: "a2", Provider: "codex", DurationSeconds: 45, TotalCostUSD: -1},
	}
	s.Recent = []Session{
		{ID: "a1", Provider: "codex", DurationSeconds: 75, TotalCostUSD: 0},
		{ID: "a3", Provider: "", DurationSeconds: 30, TotalCostUSD: 0},
	}

	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, width := range []int{30, 64} {
			lines := usageLines(s, width)
			plain := ansi.Strip(strings.Join(lines, "\n"))
			wantUnreported := tr("未上报", "unreported")
			if !strings.Contains(plain, wantUnreported) {
				t.Fatalf("en=%v width=%d expected %q in:\n%s", en, width, wantUnreported, plain)
			}
			for _, bad := range []string{"$0.00", "$0.0", "$0"} {
				if strings.Contains(plain, bad) {
					t.Fatalf("en=%v width=%d found fake zero %q in:\n%s", en, width, bad, plain)
				}
			}
			if !strings.Contains(plain, "2m 00s") || !strings.Contains(plain, "2m 30s") {
				t.Fatalf("en=%v width=%d missing summed durations in:\n%s", en, width, plain)
			}
			if !strings.Contains(plain, tr("未知", "unknown")) {
				t.Fatalf("en=%v width=%d missing unknown provider label in:\n%s", en, width, plain)
			}
			if en && strings.IndexFunc(plain, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
				t.Fatalf("english mode leaked Han characters at width=%d:\n%s", width, plain)
			}
		}
	}
}

func TestUsageSnapshotTotalCostFallbackAndEmpty(t *testing.T) {
	old := english
	defer SetEnglish(old)

	// Empty snapshot with no cost.
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		plain := ansi.Strip(strings.Join(usageLines(Snapshot{}, 48), "\n"))
		want := tr("暂无会话用量记录", "No session usage yet")
		if !strings.Contains(plain, want) {
			t.Fatalf("en=%v empty output = %q, want %q", en, plain, want)
		}
		if strings.Contains(plain, "$0") {
			t.Fatalf("en=%v empty output contains fake zero: %q", en, plain)
		}
		if en && strings.IndexFunc(plain, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			t.Fatalf("english empty output leaked Han: %q", plain)
		}
	}

	// Empty sessions with snapshot-level TotalCostUSD.
	var snapOnly Snapshot
	snapOnly.TotalCostUSD = 3.25
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		plain := ansi.Strip(strings.Join(usageLines(snapOnly, 48), "\n"))
		if !strings.Contains(plain, "$3.25") || !strings.Contains(plain, tr("未上报", "unreported")) {
			t.Fatalf("en=%v snap-only output:\n%s", en, plain)
		}
		if en && strings.IndexFunc(plain, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			t.Fatalf("english snap-only leaked Han:\n%s", plain)
		}
	}

	// Sessions present without per-session cost, but snapshot-level TotalCostUSD > 0.
	var mixed Snapshot
	mixed.Sessions = []Session{
		{ID: "x1", Provider: "codex", DurationSeconds: 60},
		{ID: "x2", Provider: "claude", DurationSeconds: 120},
	}
	mixed.TotalCostUSD = 2.50
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		plain := ansi.Strip(strings.Join(usageLines(mixed, 72), "\n"))
		if !strings.Contains(plain, "$2.50") || !strings.Contains(plain, tr("未上报", "unreported")) {
			t.Fatalf("en=%v mixed snap-total output:\n%s", en, plain)
		}
		if !strings.Contains(plain, tr("未拆分到各 provider", "without per-provider breakdown")) {
			t.Fatalf("en=%v missing breakdown note:\n%s", en, plain)
		}
		if en && strings.IndexFunc(plain, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			t.Fatalf("english mixed output leaked Han:\n%s", plain)
		}
	}
}

func TestUsageTinyCostAndTokenFormatting(t *testing.T) {
	old := english
	defer SetEnglish(old)
	SetEnglish(true)

	if got := formatUsageCost(0, false); got != "unreported" {
		t.Fatalf("formatUsageCost(0, false) = %q", got)
	}
	if got := formatUsageCost(0, true); got != "unreported" {
		t.Fatalf("formatUsageCost(0, true) = %q", got)
	}
	if got := formatUsageCost(0.00004, true); got != "<$0.0001" {
		t.Fatalf("formatUsageCost(0.00004, true) = %q", got)
	}
	if got := formatUsageCost(0.0042, true); got != "$0.0042" {
		t.Fatalf("formatUsageCost(0.0042, true) = %q", got)
	}
	if got := formatUsageCost(1.25, true); got != "$1.25" {
		t.Fatalf("formatUsageCost(1.25, true) = %q", got)
	}

	tokCases := []struct {
		n        int64
		reported bool
		want     string
	}{
		{0, false, "unreported"},
		{0, true, "unreported"},
		{500, true, "500"},
		{1000, true, "1k"},
		{1500, true, "1.5k"},
		{999_950, true, "1M"},
		{1_250_000, true, "1.2M"},
		{2_000_000, true, "2M"},
		{1_500_000_000, true, "1.5B"},
	}
	for _, tc := range tokCases {
		if got := formatUsageTokens(tc.n, tc.reported); got != tc.want {
			t.Fatalf("formatUsageTokens(%d, %v) = %q, want %q", tc.n, tc.reported, got, tc.want)
		}
	}
}

func TestUsageAnonymousSessionsNotCollapsed(t *testing.T) {
	var s Snapshot
	s.Active = []Session{
		{Provider: "codex", DurationSeconds: 10, TotalCostUSD: 0.10},
		{Provider: "codex", DurationSeconds: 20, TotalCostUSD: 0.20},
	}
	got := aggregateUsage(s)
	if got.total.sessions != 2 || got.total.durationSeconds != 30 || math.Abs(got.total.costUSD-0.30) > 1e-9 {
		t.Fatalf("anonymous sessions collapsed: %+v", got)
	}
}

func TestUsageWidthsNarrowWideAndANSISafety(t *testing.T) {
	old := english
	defer SetEnglish(old)

	var s Snapshot
	s.Active = []Session{
		{ID: "s1", Provider: "claude", DurationSeconds: 250, TotalCostUSD: 1.25},
		{ID: "s2", Provider: "codex", DurationSeconds: 500},
		{ID: "s3", Provider: "\x1b[2Jvery-long-custom-provider-name\n", DurationSeconds: 3665, TotalCostUSD: 0.0042},
		{ID: "s4", Provider: "", DurationSeconds: 12},
	}
	s.EventsBySession = map[string][]EventLine{
		"s1": {{Label: "cost", Body: `$1.25 (1200 in / 300 out)`}},
	}

	if got := usageLines(s, 0); got != nil {
		t.Fatalf("width=0 returned %v, want nil", got)
	}
	if got := usageLines(s, -5); got != nil {
		t.Fatalf("width=-5 returned %v, want nil", got)
	}

	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	widths := []int{1, 2, 4, 8, 12, 16, 20, 22, 24, 30, 34, 35, 38, 40, 44, 48, 52, 60, 80, 120}

	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, w := range widths {
			lines := usageLines(s, w)
			if len(lines) == 0 {
				t.Fatalf("en=%v width=%d returned no lines", en, w)
			}
			for i, line := range lines {
				if !utf8.ValidString(line) {
					t.Fatalf("en=%v width=%d line[%d] invalid utf8: %q", en, w, i, line)
				}
				if strings.Contains(line, "\n") {
					t.Fatalf("en=%v width=%d line[%d] contains newline: %q", en, w, i, line)
				}
				if gotW := ansi.StringWidth(line); gotW > w {
					t.Fatalf("en=%v width=%d line[%d] width=%d > %d: %q", en, w, i, gotW, w, ansi.Strip(line))
				}
				if sgr.ReplaceAllString(line, "") != ansi.Strip(line) {
					t.Fatalf("en=%v width=%d line[%d] leaked non-SGR escape: %q", en, w, i, line)
				}
			}
			if en {
				plain := ansi.Strip(strings.Join(lines, "\n"))
				if strings.IndexFunc(plain, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
					t.Fatalf("en=true width=%d leaked Han:\n%s", w, plain)
				}
			}
		}

		// Verify wide layout renders table header and aligned rows.
		widePlain := ansi.Strip(strings.Join(usageLines(s, 80), "\n"))
		if !strings.Contains(widePlain, "Provider") || !strings.Contains(widePlain, "$1.25") || !strings.Contains(widePlain, "$0.0042") || !strings.Contains(widePlain, "1.5k") {
			t.Fatalf("en=%v wide table missing expected data:\n%s", en, widePlain)
		}

		// Verify narrow layout (width=26) preserves values without chopping numbers.
		narrowPlain := ansi.Strip(strings.Join(usageLines(s, 26), "\n"))
		for _, want := range []string{"claude", "codex", "$1.25", "$0.0042", "1.5k", tr("未上报", "unreported"), tr("合计", "Total")} {
			if !strings.Contains(narrowPlain, want) {
				t.Fatalf("en=%v narrow(26) missing %q in:\n%s", en, want, narrowPlain)
			}
		}

		// Integration sanity with panelFrame across terminal widths.
		for _, frameW := range []int{34, 68, 97, 120} {
			inner := frameW - 4
			body := usageLines(s, inner)
			padded := make([]string, len(body))
			for i, l := range body {
				padded[i] = " " + l
			}
			frame := panelFrame(tr("─ 用量 ", "─ Usage "), "", padded, frameW, len(padded)+2, false)
			for i, row := range frame {
				if lipgloss.Width(row) != frameW {
					t.Fatalf("en=%v frameW=%d row[%d] width=%d: %q", en, frameW, i, lipgloss.Width(row), row)
				}
			}
		}
	}
}
