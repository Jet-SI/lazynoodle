package tui

import "testing"

func TestFailureAdvice(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		fallback := tr("查看退出前的错误日志。", "Check the error log just before exit.")
		for _, tc := range []struct{ reason, want string }{
			{tr("执行中断", "Interrupted"), tr("查看中断前的最后一条记录。", "Check the last entry before interruption.")},
			{tr("权限受限", "Permission denied"), tr("核对被拒操作所需的权限。", "Check permissions for the denied action.")},
			{tr("疑似权限受限", "Likely blocked"), tr("查看日志中是否有权限错误。", "Check logs for permission errors.")},
			{tr("超时", "Timeout"), tr("核对耗时最长的步骤和超时设置。", "Check the slowest step and timeout setting.")},
			{tr("异常退出", "Abnormal exit"), fallback},
			{"unknown", fallback},
			{"", fallback},
		} {
			if got := failureAdvice(tc.reason); got != tc.want {
				t.Errorf("english=%t failureAdvice(%q) = %q, want %q", en, tc.reason, got, tc.want)
			}
		}
	}
}
