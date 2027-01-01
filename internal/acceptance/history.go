package acceptance

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// History is diagnostic only. Merge decisions always use the current record.
func attempts(path, order string) string {
	return filepath.Join(filepath.Dir(path), "attempts", digest([]byte(order)))
}

// Record invalidates the previous pass before checks begin and writes the
// complete audit record before allowing a new pass to become current.
func Record(path string, e Evidence) error {
	dir := attempts(path, e.Order)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := e.At.UTC().Format("20060102T150405.000000000Z") + ".json"
	target := filepath.Join(dir, name)
	if e.State == "running" {
		if err := Save(path, e); err != nil {
			return err
		}
		return writeResult(target, e)
	}
	if err := writeResult(target, e); err != nil {
		return err
	}
	return Save(path, e)
}

// History returns newest first, even after the order leaves pending review.
func History(path, order string) ([]Evidence, error) {
	list := []Evidence{}
	dir := attempts(path, order)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return list, nil
	}
	if err != nil {
		return nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var e Evidence
		if err = json.Unmarshal(b, &e); err != nil {
			return nil, err
		}
		if e.Order != order {
			return nil, errors.New("unexpected order in verification history")
		}
		if e.State == "running" {
			if len(list) > 0 {
				e.State = "interrupted"
			} else if lock, err := Lock(path, order); err == nil {
				lock.Close()
				e.State = "interrupted"
			}
		}
		list = append(list, e)
	}
	return list, nil
}
