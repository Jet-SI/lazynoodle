package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Keep the on-disk schema independent of jobs, prompts and plan metadata.
type rosterEntry struct {
	Worker   string `json:"worker"`
	Model    string `json:"model"`
	Reviewer string `json:"reviewer"`
}

type roster []rosterEntry

func (r roster) valid() bool {
	if len(r) < 1 || len(r) > 6 {
		return false
	}
	for _, x := range r {
		if x.Worker == "" || x.Reviewer == "" || x.Worker == x.Reviewer ||
			!slices.Contains(agents, x.Worker) || !slices.Contains(agents, x.Reviewer) ||
			(x.Model != "" && !modelID.MatchString(x.Model)) {
			return false
		}
	}
	return true
}

func rosterPath(slot string, create bool) (string, error) {
	dir, err := configDir()
	if err != nil || !filepath.IsAbs(dir) || (slot != "a" && slot != "b" && slot != "c") {
		return "", errors.New("invalid roster path")
	}
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("invalid roster directory")
	}
	path := filepath.Join(dir, "roster-"+slot+".json")
	info, err = os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("invalid roster file")
	}
	return path, nil
}

func readRoster(slot string) (roster, error) {
	path, err := rosterPath(slot, false)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 4096
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	var r roster
	if len(data) > limit || json.Unmarshal(data, &r) != nil || !r.valid() {
		return nil, errors.New("invalid roster")
	}
	// Accept only our schema, including an explicit model for every entry.
	canonical, err := json.Marshal(r)
	if err != nil || strings.TrimSpace(string(data)) != string(canonical) {
		return nil, errors.New("unexpected roster fields")
	}
	return r, nil
}

func currentRoster(steps []teamStep) roster {
	r := make(roster, len(steps))
	for i, x := range steps {
		r[i] = rosterEntry{x.Work.Agent, x.WorkModel, x.Review.Agent}
	}
	return r
}
func saveRoster(slot string, steps []teamStep) error {
	r := currentRoster(steps)
	if !r.valid() {
		return errors.New("invalid assignments")
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	path, err := rosterPath(slot, true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".roster-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (e *assignmentEditor) rosterKey(key string) bool {
	if e.modelInput {
		return false
	}
	slot := strings.ToLower(key)
	switch slot {
	case "a", "b", "c":
	default:
		return false
	}
	label := strings.ToUpper(slot)
	r, err := readRoster(slot)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		e.notice = tr("预设无效或不可读 ", "Bad/unreadable slot ") + label
		return true
	}
	if key == label {
		confirm := fmt.Sprintf(tr("再按 %s 覆盖预设", "Press %s to overwrite"), label)
		if err == nil && e.notice != confirm {
			e.notice = confirm
			return true
		}
		if saveRoster(slot, e.draft.Steps) != nil {
			e.notice = tr("保存失败 ", "Save failed ") + label
		} else {
			e.notice = tr("已保存预设 ", "Saved slot ") + label
		}
		return true
	}
	switch {
	case err != nil:
		e.notice = tr("空预设 ", "Empty slot ") + label
	case len(r) != len(e.draft.Steps):
		e.notice = fmt.Sprintf(tr("%s 需 %d 个任务", "%s needs %d tasks"), label, len(r))
	default:
		for i, v := range r {
			x := &e.draft.Steps[i]
			x.setWorker(v.Worker)
			x.WorkModel = v.Model
			x.Review.Agent = v.Reviewer
		}
		e.notice = tr("已载入草稿 ", "Loaded into draft ") + label
	}
	return true
}
