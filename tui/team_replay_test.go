package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
	"time"
)

func TestTeamReplayEvidence(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		id := newTeam("test").Plan.ID
		head := strings.Repeat("a", 40)
		report := "{\"head\":\"" + head + "\",\"verdict\":\"pass\",\"summary\":\"secret detail\"}"
		w := NewWorkspace(Options{})
		history := []record{
			{ID: "review", Order: id + "-1-retry-r1-check", Title: "Read-only review of " + head + ". Inspect", Body: report, State: "completed", Started: time.Unix(3, 0)},
			{ID: "work", Order: id + "-1-retry-r1", Title: "Fix parser", State: "completed", Body: "worker text", Started: time.Unix(2, 0)},
			{ID: "plan", Order: id, Title: "planner", Body: "raw plan", Started: time.Unix(1, 0)},
			{ID: "other", Order: id + "-10", Title: "unrelated", Decision: "merged"},
		}
		w.snapshot.History.Records = history
		rows := w.knowledge(nil)
		if len(rows) != 4 || rows[0].key != "replay:"+id || rows[1].Body != report {
			t.Fatal(rows)
		}
		body := rows[0].Body
		if !strings.Contains(body, tr("审查通过", "Passed")) || strings.Contains(body, "secret detail") || strings.Contains(body, "unrelated") || strings.Index(body, "Fix parser") > strings.Index(body, head[:8]) || !strings.Contains(body, tr("暂无记录", "No recorded decisions")) {
			t.Fatal(body)
		}
		history[1].Decision = "merged"
		history[0].Title = "只读审查提交 " + strings.Repeat("b", 40) + "，使用"
		body = w.knowledge(nil)[0].Body
		if !strings.Contains(body, tr("结论未核实", "Verdict unverified")) || !strings.Contains(body, ansiState("merged")) || strings.Contains(body, tr("审查通过", "Passed")) {
			t.Fatal(body)
		}
		if len(replayRows(history[:2])) != 0 {
			t.Fatal("missing plan")
		}
	}
}
func TestTeamBlockerJump(t *testing.T) {
	w := teamTouchFixture(executing)
	w.teamOpen = false
	a, b, c := &w.team.Steps[0], &w.team.Steps[1], &w.team.Steps[2]
	a.Work.Done = true
	b.Review.Sent = true
	c.After = []int{1, 2}
	for _, reviewDone := range []bool{false, true} {
		b.Review.Done = reviewDone
		w.rows = w.dependencyRows(w.team)
		w.choose(len(w.rows) - 1)
		w.page = 1
		w.tabs[1] = 0
		v, _ := w.Update(tea.KeyPressMsg{Code: 'b', Text: "B", Mod: tea.ModShift})
		w = v.(Workspace)
		if w.pool != nil {
			t.Fatal("intercepted by work pool")
		}
		target := b.Review.ID
		if reviewDone {
			target = b.Work.ID
		}
		if w.rows[w.pos].Order != target {
			t.Fatal(w.pos, w.rows[w.pos].Order, target)
		}
	}
	w.team.Paused = true
	w.rows = w.dependencyRows(w.team)
	if w.rows[len(w.rows)-1].graphData.blocker != "" {
		t.Fatal("pause is not a dependency")
	}
}
func TestTeamCommonAssignmentTitles(t *testing.T) {
	w := teamTouchFixture(executing)
	w.teamOpen = false
	w.team.Steps = w.team.Steps[:2]
	w.team.Steps[0].Prompt = "LazyNoodle v2.5 A 冲突预判"
	w.team.Steps[1].Prompt = "LazyNoodle v2.5 B 上下文交接"
	if got := stepLabels(w.team); got[0] != "A · 冲突预判" || got[1] != "B · 上下文交接" {
		t.Fatal(got)
	}
	w.team.Steps[1].Prompt = "LazyNoodle v2.6 B 其他任务"
	if got := stepLabels(w.team); got[0] != w.team.Steps[0].Prompt {
		t.Fatal(got)
	}
}

func TestReplayParallelTitleAndClock(t *testing.T) {
	id := newTeam("title").Plan.ID
	at := time.Date(2027, 1, 2, 21, 0, 0, 0, time.Local)
	records := []record{
		{ID: "plan", Order: id, Started: at},
		{ID: "a", Order: id + "-1", Started: at.Add(time.Minute), Title: "LazyNoodle v2.5 A 冲突预判。范围"},
		{ID: "b", Order: id + "-2", Started: at.Add(2 * time.Minute), Title: "LazyNoodle v2.5 B 上下文交接。范围"},
		{ID: "retry", Order: id + "-2-retry", Started: at.Add(3 * time.Minute), Title: "duplicate"},
	}
	r := replayRows(records)["retry"]
	if !strings.HasSuffix(r.Title, "冲突预判 / 上下文交接") || !strings.Contains(r.Body, "21:01:00") || strings.Contains(r.Body, "2027-01-02") {
		t.Fatal(r)
	}
	records[3].Started = at.AddDate(0, 0, 1)
	if !strings.Contains(replayRows(records)["retry"].Body, "2027-01-03") {
		t.Fatal("lost date on overnight run")
	}
}
