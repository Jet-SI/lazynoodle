package tui

import "fmt"

// Source is the actual upstream node (possibly a review), step is the
// one-based assignment shown in the approved plan.
type scopeEdge struct {
	source, step int
	reason       string
}

type nodeData struct {
	blocker     string
	conflicts   []scopeEdge
	context     float64
	done, total int
}

func (r row) metric() string {
	d := r.graphData
	switch {
	case d.total > 0:
		return fmt.Sprintf(tr("任务 %d/%d", "Tasks %d/%d"), d.done, d.total)
	case d.context > 0 && runningState(r.State):
		return fmt.Sprintf("ctx %.0f%%", 100*d.context)
	case r.ReportedTokens > 0:
		return formatUsageTokens(r.ReportedTokens, true) + " tok"
	}
	return ""
}

func (r row) nodeInfo() string {
	if m := r.metric(); m != "" {
		if r.Agent == "" {
			return m
		}
		return one(r.Agent) + " · " + m
	}
	return one(r.Agent)
}
