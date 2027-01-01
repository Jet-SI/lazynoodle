package tui

func orderLifecycle(r record, pending bool, checks string) string {
	if pending {
		switch checks {
		case "superseded":
			return tr("旧稿 · 已被返工替代", "Superseded revision")
		case "":
			return tr("待人工审核 · 查看差异", "Manual review pending · Inspect changes")
		case "failed":
			return tr("验收失败 · 修复后重验", "Checks failed · Fix and rerun")
		case "stale":
			return tr("验收已过期 · 重新验收", "Checks stale · Rerun checks")
		case "missing":
			return tr("待验收 · 运行验收", "Checks pending · Run checks")
		case "passed":
			return tr("验收通过 · 待人工合并", "Checks passed · Awaiting manual merge")
		case "running":
			return tr("验收中 · 等待结果", "Checks running · Wait for results")
		case "unavailable":
			return tr("验收受阻 · 检查验收环境", "Checks blocked · Inspect check environment")
		default:
			return tr("验收状态未知 · 核查结果", "Checks unknown · Verify results")
		}
	}

	switch r.Decision {
	case "merged":
		return tr("已合并 · 查看交付记录", "Merged · View delivery record")
	case "rejected":
		return tr("已拒绝 · 查看审核意见", "Rejected · Read review feedback")
	}

	switch r.State {
	case "failed", "error":
		return tr("执行失败 · 查看日志", "Execution failed · Inspect logs")
	case "running", "active", "spawning", "merging", "stuck":
		return tr("运行中 · 查看进度", "Running · Check progress")
	case "pending", "queued", "ready":
		return tr("排队中 · 等待调度", "Queued · Await dispatch")
	case "done", "completed", "exited":
		return tr("执行结束 · 核实交付结果", "Execution finished · Verify delivery")
	default:
		return tr("状态待确认 · 查看工单详情", "Status unclear · View order details")
	}
}
