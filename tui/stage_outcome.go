package tui

import "strings"

// The scheduler also emits stage.failed for decisions made after execution.
// Only structured evidence for this session can distinguish those outcomes.
type deliveryOutcome uint8

const (
	noDeliveryOutcome deliveryOutcome = iota
	mergeFailed
	changesRequested
	deliveryRejected
)

func deliveryReason(reason string) deliveryOutcome {
	switch {
	case reason == "merge failed" || strings.HasPrefix(reason, "merge failed:"):
		return mergeFailed
	case reason == "changes requested" || strings.HasPrefix(reason, "changes requested:"):
		return changesRequested
	case reason == "rejected by user":
		return deliveryRejected
	}
	return noDeliveryOutcome
}

func (events eventIndex) delivery(order, session string, index int) deliveryOutcome {
	if session == "" {
		return noDeliveryOutcome
	}
	if end, ok := events.ends[session]; ok && end.order == order && end.index == index && end.failed {
		return deliveryReason(end.reason)
	}
	if ref := events.stages[session]; ref.Session == session && ref.Order == order && ref.Index == index {
		return deliveryReason(ref.Reason)
	}
	return noDeliveryOutcome
}

func (s Snapshot) retryBlocked(order, session string) bool {
	events := s.History.events
	if e, ok := events.terminal[order]; ok {
		if !e.failed || e.rejected || e.deliveryFailure || session != "" && e.session != "" && e.session != session {
			return true
		}
		if session == "" {
			session = e.session
		}
	}
	if session == "" {
		return false
	}
	return events.delivery(order, session, 0) != noDeliveryOutcome || events.decisions["session:"+session] != "" || s.History.Index[session].Decision != ""
}
