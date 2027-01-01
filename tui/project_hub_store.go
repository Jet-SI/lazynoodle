package tui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

type projectHistory struct {
	Views  map[string]viewBookmark `json:"views,omitempty"`
	Stars  []string                `json:"stars"`
	Recent []string                `json:"recent"`
}

func readProjects() (projectHistory, string, error) {
	var h projectHistory
	dir, err := configDir()
	if err != nil || !filepath.IsAbs(dir) {
		return h, "", errors.New(tr("配置目录必须为绝对路径", "Use an absolute config directory"))
	}
	if info, e := os.Lstat(dir); e == nil && !info.IsDir() {
		return h, "", errors.New(tr("项目记录目录不可用", "Invalid project history directory"))
	}
	file := filepath.Join(dir, "projects.json")
	info, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return h, file, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return h, file, errors.New(tr("项目记录需要私有普通文件", "Project history must be a private regular file"))
	}
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &h) != nil {
		return projectHistory{}, file, errors.New(tr("无法读取项目记录", "Cannot read project history"))
	}
	return h, file, nil
}

func updateProjects(change func(*projectHistory)) error {
	h, file, err := readProjects()
	if err != nil {
		return err
	}
	change(&h)
	dir := filepath.Dir(file)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".projects-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(h)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), file)
}

// NoteProject records successful connections only. Discovery never adds recents.
func NoteProject(root string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	return updateProjects(func(h *projectHistory) {
		h.Recent = append([]string{root}, slices.DeleteFunc(h.Recent, func(s string) bool { return s == root })...)
		h.Recent = h.Recent[:min(30, len(h.Recent))]
	})
}

func projectDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

// Check ancestors first so a saved path cannot silently move through a link.
// macOS exposes its system temp paths via /var and /tmp.
func projectPath(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	parent := filepath.Dir(path)
	if parent != path {
		if runtime.GOOS == "darwin" && (parent == "/var" || parent == "/tmp") {
			return projectDir(path)
		}
		if !projectPath(parent) {
			return false
		}
	}
	return projectDir(path)
}

func hasProjectConfig(root string) bool {
	info, err := os.Lstat(filepath.Join(root, ".noodle.toml"))
	return err == nil && info.Mode().IsRegular()
}

func configuredProject(root string) bool {
	return projectPath(root) && hasProjectConfig(root)
}

// Only the explicitly requested directory and its direct children are scanned.
func discoverProjects(dir string, h projectHistory) ([]projectSummary, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if !projectPath(dir) {
		return nil, errors.New(tr("请选择非链接目录", "Choose a directory that is not a symlink"))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var items []projectSummary
	seen := map[string]bool{}
	add := func(root string, discovered bool) {
		// ReadDir already verified the parent and child type for scan results.
		if seen[root] || (!discovered && !projectPath(root)) || !hasProjectConfig(root) {
			return
		}
		seen[root] = true
		items = append(items, projectSummary{Root: root, Loading: true, Starred: slices.Contains(h.Stars, root), Recent: slices.Contains(h.Recent, root)})
	}
	for _, root := range h.Stars {
		add(root, false)
	}
	for _, root := range h.Recent {
		add(root, false)
	}
	add(dir, true)
	for _, e := range entries {
		if e.IsDir() {
			add(filepath.Join(dir, e.Name()), true)
		}
	}
	return items, nil
}
