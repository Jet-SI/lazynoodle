package tui

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	explicitTeam = regexp.MustCompile(`(?i)并行|串行|拆分|多个|分工|依赖|分别|重构|迁移|审查|复核|审核|发布|发版|跨模块|并且|同时|然后|团队|[;；\n]|\b(team|parallel|split|refactor|migrate|migration|review|release|audit|multiple|then|and|agents)\b`)
	smallEdit    = regexp.MustCompile(`(?i)错别字|拼写|文案|仅改|只改|单文件|重命名|\b(typo|spelling|wording|rename|single file)\b`)
	fileMention  = regexp.MustCompile(`[A-Za-z0-9_./-]+\.[A-Za-z][A-Za-z0-9]{0,10}\b`)
)

// This hint never bypasses Team approval. Keep ambiguous requests with
// the planner and preserve explicit review, audit and workflow choices.
func (w Workspace) singleSuggested() bool {
	t, e := w.team, w.taskEditor
	if t == nil || t.Phase != proposed || t.Ticket != nil || t.Template != 0 || t.undoPlanner != "" || t.Rework || t.BudgetUSD != 0 || t.ShareSummaries || !e.open || e.edit || e.plan != "team" || strings.TrimSpace(e.prompt) != t.Goal {
		return false
	}
	return utf8.RuneCountInString(t.Goal) <= 160 && smallEdit.MatchString(t.Goal) && !explicitTeam.MatchString(t.Goal) && len(fileMention.FindAllString(t.Goal, 2)) < 2
}

func (w *Workspace) singleDraft() {
	if !w.singleSuggested() {
		return
	}
	w.team, w.teamOpen, w.teamScroll = nil, false, 0
	w.taskEditor.plan = ""
	w.taskEditor.field = fieldPrompt
	w.taskEditor.route()
}

const decompositionGuide = " Choose the smallest useful plan. Use one task for a localized change with its own tests. Split only independently verifiable deliverables or necessary sequential handoffs. Each task must include its acceptance check. Keep explicit user task boundaries and required order. Never invent extra tasks to fill capacity."
