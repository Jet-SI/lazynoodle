package tui

func failureAdvice(reason string) string {
	switch reason {
	case tr("合并失败", "Merge failed"):
		return tr("检查主工作区和合并冲突。", "Check the main checkout and merge conflicts.")
	case tr("要求返工", "Changes requested"):
		return tr("先查看审核意见。", "Read the review feedback first.")
	case tr("执行中断", "Interrupted"):
		return tr("查看中断前的最后一条记录。", "Check the last entry before interruption.")
	case tr("权限受限", "Permission denied"):
		return tr("核对被拒操作所需的权限。", "Check permissions for the denied action.")
	case tr("疑似权限受限", "Likely blocked"):
		return tr("查看日志中是否有权限错误。", "Check logs for permission errors.")
	case tr("超时", "Timeout"):
		return tr("核对耗时最长的步骤和超时设置。", "Check the slowest step and timeout setting.")
	default:
		return tr("查看退出前的错误日志。", "Check the error log just before exit.")
	}
}
