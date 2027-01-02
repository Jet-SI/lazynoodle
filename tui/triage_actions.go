package tui

import (
	"regexp"
	"strings"

	"lazynoodle/internal/snapshot"
)

// Match explicit provider diagnostics, never bare status numbers in a report.
var quotaFailure = regexp.MustCompile(`(?i)insufficient_quota|quota (exceeded|exhausted)|credit balance is too low|额度已用尽`)
var limitFailure = regexp.MustCompile(`(?i)rate[_ -]limit[_ -]exceeded|too many requests|\bhttp(?:/\d(?:\.\d)?)?[: ]+429\b|请求过于频繁`)
var authFailure = regexp.MustCompile(`(?i)invalid[_ -]api[_ -]key|authentication[_ -](failed|error)|401 unauthorized|token (has )?expired|登录已过期`)
var connectionFailure = regexp.MustCompile(`(?i)\b(econnrefused|econnreset|enotfound|eai_again)\b|connection (refused|reset by peer)|no such host|无法连接服务器`)
var contextFailure = regexp.MustCompile(`(?i)context_length_exceeded|maximum context length|context window exceeded|prompt is too long|上下文长度超限`)
var serviceFailure = regexp.MustCompile(`(?i)\b(503 service unavailable|502 bad gateway|overloaded_error)\b|服务暂不可用`)

var permissionFailure = regexp.MustCompile(`(?i)access denied|operation not permitted|eacces|eperm|unauthorized|forbidden|permission[_ ]denied|权限不足|没有权限|权限被拒|无权限|拒绝访问`)
var timeoutFailure = regexp.MustCompile(`(?i)timed?[- _]?out|deadline exceeded|超时`)

func sessionFailure(s Snapshot, id string) string {
	rec := s.History.Index[id]
	rec.ID = id
	return failureLabel(s, rec)
}

func failureLabel(s Snapshot, r record) string {
	switch s.History.events.delivery(r.Order, r.ID, r.Index) {
	case mergeFailed:
		return tr("合并失败", "Merge failed")
	case changesRequested:
		return tr("要求返工", "Changes requested")
	case deliveryRejected:
		return tr("已拒绝", "Rejected")
	}
	for _, text := range []string{s.History.events.stages[r.ID].Reason, r.Action, r.Body} {
		switch {
		case interrupted(text):
			return tr("执行中断", "Interrupted")
		case quotaFailure.MatchString(text):
			return tr("额度不足", "Quota exhausted")
		case limitFailure.MatchString(text):
			return tr("请求限流", "Rate limited")
		case authFailure.MatchString(text):
			return tr("认证失败", "Authentication failed")
		case contextFailure.MatchString(text):
			return tr("上下文过长", "Context too long")
		case serviceFailure.MatchString(text):
			return tr("服务不可用", "Service unavailable")
		case connectionFailure.MatchString(text):
			return tr("连接失败", "Connection failed")
		case permissionFailure.MatchString(text):
			return tr("权限受限", "Permission denied")
		case timeoutFailure.MatchString(text):
			return tr("超时", "Timeout")
		}
	}
	if blockedWriteReport(r) {
		return tr("疑似权限受限", "Likely blocked")
	}
	return tr("异常退出", "Abnormal exit")
}

func (w Workspace) draftStage(r record) (snapshot.Stage, bool) {
	var stage snapshot.Stage
	for _, o := range w.snapshot.Orders {
		if o.ID != r.Order {
			continue
		}
		a, ok := failedStage(w.snapshot, o)
		if !ok || stage.SessionID != "" || a.SessionID != r.ID || strings.TrimSpace(a.Prompt) == "" || plain(a.Prompt) != a.Prompt {
			return snapshot.Stage{}, false
		}
		stage = a
	}
	return stage, stage.SessionID != ""
}

func (w Workspace) triageHint(r record) string {
	var hint string
	if w.triage.marked(r.Order, r.ID) {
		hint = tr("r 恢复", "r Restore")
	} else if r.State == "failed" {
		hint = tr("s 解决 a 归档 i 忽略", "s Resolve a Archive i Ignore")
	}
	if _, ok := w.draftStage(r); ok {
		hint += tr(" d 草稿", " d Draft")
	}
	return hint
}

func (w *Workspace) triageKey(key string, r record) {
	m := w.monitor
	switch key {
	case "d":
		stage, ok := w.draftStage(r)
		if !ok {
			m.notice = tr("原任务提示不可用", "Original prompt unavailable")
			return
		}
		w.taskEditor.OpenNew()
		w.taskEditor.prompt = stage.Prompt
		w.taskEditor.taskType = indexOfOrZero(taskTypes, stage.TaskKey)
		w.taskEditor.route()
		w.monitor = nil
		return
	case "r":
		if !w.triage.marked(r.Order, r.ID) {
			return
		}
	case "a", "i", "s":
		if r.State != "failed" || protectedFailure(w.snapshot, r.Order, r.ID) {
			return
		}
	default:
		return
	}
	if err := w.saveTriage(r, key); err != nil {
		m.notice = tr("本地归档保存失败", "Cannot save local archive")
		return
	}
	m.notice = tr("已归档 · h 历史恢复", "Archived · h History to restore")
	if key == "s" {
		m.notice = tr("已解决 · h 历史恢复", "Resolved · h History to restore")
	}
	if key == "i" {
		m.notice = tr("已忽略 · h 历史恢复", "Ignored · h History to restore")
	}
	if m.history && key != "r" {
		for i, row := range w.issueRows() {
			if row.ID == r.ID {
				m.pos = i
				break
			}
		}
		m.notice = tr("r 恢复", "r Restore")
	}
	if key == "r" {
		m.notice = tr("已恢复", "Restored")
		m.detail = nil
		m.offset = 0
	}
	w.rebuild()
}
