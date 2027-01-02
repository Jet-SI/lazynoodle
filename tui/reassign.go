package tui

import (
	"errors"
	"reflect"
	"slices"
)

// The caller checks provider availability for the active scheduler.
func (s runStore) reassign(view *teamRun, pid, orderID, provider string) (*teamRun, error) {
	l, err := s.lock(".lock")
	if err != nil {
		return nil, err
	}
	defer l.Close()
	t, err := s.load()
	if err != nil {
		return nil, err
	}
	// Another panel may have reassigned the same order without changing phase.
	if t == nil || pid == "" || t.Scheduler != pid || !reflect.DeepEqual(t, view) {
		return nil, errors.New(tr("团队状态已变化，请刷新", "Team changed. Refresh first."))
	}
	if t.Phase != executing || !t.Paused || t.Sending != "" || t.Failure != nil {
		return nil, errors.New(tr("请先暂停执行并等待派发结束", "Pause execution and wait for dispatch to finish"))
	}
	if t.Factory != nil || !t.Strict || t.Ticket != nil || t.PolicyHash != "" || t.Template == builtinCount || t.Custom != (workflow{}) {
		return nil, errors.New(tr("当前流程不支持改派", "This workflow does not support reassignment"))
	}
	for i := range t.Steps {
		x := &t.Steps[i]
		if x.Work.ID != orderID {
			continue
		}
		if orderID == "" || x.Work.Sent || x.Work.Done || len(x.Rounds) != 0 || x.Review.Sent || x.Review.Done {
			break
		}
		if provider == "" || !slices.Contains(agents, provider) || provider == x.Work.Agent || provider == x.Review.Agent {
			return nil, errors.New(tr("请选择不同于原执行者和审核者的有效执行者", "Choose a valid provider distinct from the worker and reviewer"))
		}
		x.setWorker(provider)
		if err := s.save(t); err != nil {
			return nil, err
		}
		return t, nil
	}
	return nil, errors.New(tr("只能改派尚未派发的执行任务", "Only undispatched work can be reassigned"))
}
