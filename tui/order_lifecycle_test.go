package tui

import "testing"

func TestOrderLifecycle(t *testing.T) {
	defer SetEnglish(english)
	for _, tc := range []struct {
		pending                 bool
		checks, decision, state string
		zh, en                  string
	}{
		{true, "", "merged", "completed", "待人工审核 · 查看差异", "Manual review pending · Inspect changes"},
		{true, "failed", "rejected", "failed", "验收失败 · 修复后重验", "Checks failed · Fix and rerun"},
		{true, "stale", "", "done", "验收已过期 · 重新验收", "Checks stale · Rerun checks"},
		{true, "missing", "", "completed", "待验收 · 运行验收", "Checks pending · Run checks"},
		{true, "passed", "merged", "done", "验收通过 · 待人工合并", "Checks passed · Awaiting manual merge"},
		{true, "running", "", "running", "验收中 · 等待结果", "Checks running · Wait for results"},
		{true, "unavailable", "", "queued", "验收受阻 · 检查验收环境", "Checks blocked · Inspect check environment"},
		{true, "unknown", "", "", "验收状态未知 · 核查结果", "Checks unknown · Verify results"},
		{false, "", "merged", "completed", "已合并 · 查看交付记录", "Merged · View delivery record"},
		{false, "passed", "rejected", "done", "已拒绝 · 查看审核意见", "Rejected · Read review feedback"},
		{false, "", "", "failed", "执行失败 · 查看日志", "Execution failed · Inspect logs"},
		{false, "", "", "running", "运行中 · 查看进度", "Running · Check progress"},
		{false, "", "", "queued", "排队中 · 等待调度", "Queued · Await dispatch"},
		{false, "passed", "", "completed", "执行结束 · 核实交付结果", "Execution finished · Verify delivery"},
		{false, "", "", "done", "执行结束 · 核实交付结果", "Execution finished · Verify delivery"},
		{false, "", "", "", "状态待确认 · 查看工单详情", "Status unclear · View order details"},
	} {
		r := record{Decision: tc.decision, State: tc.state}
		for i, want := range []string{tc.zh, tc.en} {
			SetEnglish(i == 1)
			if got := orderLifecycle(r, tc.pending, tc.checks); got != want {
				t.Errorf("pending=%t checks=%q decision=%q state=%q: got %q, want %q", tc.pending, tc.checks, tc.decision, tc.state, got, want)
			}
		}
	}
}
