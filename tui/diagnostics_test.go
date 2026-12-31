package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestStructuredArchiveUsage(t *testing.T) {
	turn := "{\"type\":\"turn.completed\",\"usage\":{\"input_tokens\":10,\"cached_input_tokens\":8,\"output_tokens\":2}}\n"
	for _, tc := range []struct {
		raw    string
		tokens int64
		cost   float64
	}{
		{turn + turn, 24, 0},
		{`{"type":"result","total_cost_usd":1.5,"usage":{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":4}}`, 10, 1.5},
		{`{"event":"result","usage":{"total_tokens":75}}`, 75, 0},
		{`{"type":"result","result":"cost_usd=20 tokens=100"}`, 0, 0},
		{strings.Repeat("x", 256<<10) + "\n" + turn, 0, 0},
	} {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "raw.ndjson"), []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		var u usageSession
		readReportUsage(d, &u)
		n, ok := u.finalTokens()
		usd, billed := u.finalCost()
		if n != tc.tokens || usd != tc.cost || ok != (n > 0) || billed != (usd > 0) {
			t.Errorf("want %d %v, got %+v", tc.tokens, tc.cost, u)
		}
	}
}
func TestHistoryCoverage(t *testing.T) {
	r := record{ID: "x", Agent: "claude", ReportedUSD: 1.5, ReportedTokens: 85}
	var s Snapshot
	s.Recent = []Session{{ID: "x", Provider: "claude"}}
	s.History = archive{Records: []record{r}, Index: map[string]record{"x": r}}
	p := aggregateUsage(s).total
	if p.sessions != 1 || p.reportedCost != 1 || p.reportedTokens != 1 || p.tokens != 85 || p.costUSD != 1.5 {
		t.Fatal(p)
	}
}
func TestHealthAdvisory(t *testing.T) {
	var w Workspace
	h := &w.snapshot.History
	for i, body := range []string{"写入权限被拒绝", "当前环境拒绝了对工作树文件的写入", "写入权限未被拒绝", "write permission denied", "write permission denied"} {
		r := record{ID: strconv.Itoa(i), Agent: "claude", State: "completed", Body: body}
		if i == 3 {
			r.Decision = "merged"
		}
		if i == 4 {
			r.Decision = "rejected"
		}
		h.Records = append(h.Records, r)
	}
	if x := agentHealth(*h, "claude"); x.Score != 50 || x.Blocked != 2 || x.Unknown != 1 {
		t.Fatal(x)
	}
	h.Records = nil
	for i := 0; i < 5; i++ {
		h.Records = append(h.Records, record{ID: strconv.Itoa(i), Agent: "agy", State: "failed"})
		if (w.recommend("agy", true, "").reason != "") != (i == 4) {
			t.Fatal(i)
		}
	}
	if w.issue("agy", true) != "" || w.recommend("agy", false, "").reason != "" {
		t.Fatal("advisory became a hard exclusion")
	}
}
