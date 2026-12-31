package tui

import "testing"

func TestReportEvidence(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"创建 tui/project_picker.go 时写入权限被拒绝，按任务要求我已停止。", true},
		{"Write permission denied", true},
		{"Read permission denied", false},
		{"写入权限未被拒绝", false},
		{"需要检查写入权限。", false},
		{"测试权限不足", false},
		{"编辑文件的权限被拒绝", true},
		{"已成功修复写入权限检查。", false},
	} {
		h := archive{Records: []record{{Agent: "claude", Body: tc.text, State: "exited"}}}
		if recentWriteDenial(h, "claude") != tc.want || recentWriteDenial(h, "codex") {
			t.Error(tc)
		}
	}
	denied := record{Agent: "claude", Body: "写入权限被拒绝", State: "done"}
	h := archive{Records: []record{{Agent: "claude", Body: "已完成并提交 abc123", State: "done"}, denied}}
	if recentWriteDenial(h, "claude") {
		t.Fatal("success ignored")
	}
	h.Records = nil
	for i := 0; i < 5; i++ {
		h.Records = append(h.Records, record{Agent: "claude", Body: "read only", State: "done"})
	}
	h.Records = append(h.Records, denied)
	if recentWriteDenial(h, "claude") {
		t.Fatal("stale warning")
	}
}
