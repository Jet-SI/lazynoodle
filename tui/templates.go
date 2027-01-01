package tui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"

	"github.com/BurntSushi/toml"
)

const templateLimit = 64 << 10
const templateFile = "templates.toml"

type templateDocument struct {
	Workflows map[string]string `toml:"workflows"`
}

func templateDir() (string, error) {
	dir, err := configDir()
	if err != nil || !filepath.IsAbs(dir) {
		return "", errors.New(tr("用户配置路径必须为绝对路径", "Expected an absolute user configuration path"))
	}
	return dir, nil
}

// Only tui.toml may contain settings other than workflows.
func readTemplates(path string, preferences, optional bool) (map[string]string, error) {
	info, err := os.Lstat(path)
	if optional && os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf(tr("需要可读的普通文件 %q", "Expected a readable regular file %q"), path)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf(tr("无法打开 %q", "Cannot open %q"), path)
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf(tr("文件已变化 %q", "File changed %q"), path)
	}
	data, err := io.ReadAll(io.LimitReader(f, templateLimit+1))
	if err != nil || len(data) > templateLimit {
		return nil, fmt.Errorf(tr("读取失败或文件超过 64 KiB %q", "Read failed or file exceeds 64 KiB %q"), path)
	}
	var doc templateDocument
	meta, err := toml.Decode(string(data), &doc)
	if err != nil || !preferences && (len(meta.Undecoded()) != 0 || len(doc.Workflows) == 0) {
		return nil, fmt.Errorf(tr("无效的工作流 TOML %q", "Invalid workflow TOML %q"), path)
	}
	if !preferences {
		for _, key := range meta.Keys() {
			if key[0] != "workflows" {
				return nil, errors.New(tr("仅允许 [workflows]", "Only [workflows] is allowed"))
			}
		}
		// A personal prompt must not masquerade as a built-in, especially
		// the read-only release audit.
		for name := range doc.Workflows {
			switch strings.ToLower(name) {
			case "开发", "修复", "发版检查", "测试先行", "重构", "develop", "fix", "release audit", "test first", "refactor":
				return nil, fmt.Errorf(tr("内置模板名已保留 %q", "Reserved built-in name %q"), name)
			}
		}
	}
	return doc.Workflows, nil
}

func mergeTemplates(groups ...map[string]string) ([]workflow, error) {
	all := make(map[string]string)
	for _, group := range groups {
		for name, guide := range group {
			if _, exists := all[name]; exists {
				return nil, fmt.Errorf(tr("模板重名 %q", "Duplicate template %q"), name)
			}
			for _, r := range name + guide {
				if unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
					return nil, errors.New(tr("模板包含不可见格式字符", "Template contains hidden formatting characters"))
				}
			}
			all[name] = guide
		}
	}
	items, err := configuredWorkflows(all)
	if err != nil {
		return nil, fmt.Errorf(tr("工作流无效（合计最多 16 项）%w", "Invalid workflows (16 total maximum): %w"), err)
	}
	return items, nil
}

func templateMap(items []workflow) map[string]string {
	m := make(map[string]string, len(items))
	for _, item := range items {
		m[item.Name] = item.Guide
	}
	return m
}

// LoadTemplates extends the preferences already loaded for F5. Publish only
// after validating the entire library.
func LoadTemplates() error {
	dir, err := templateDir()
	if err != nil {
		return err
	}
	lib, err := readTemplates(filepath.Join(dir, templateFile), false, true)
	if err != nil || len(lib) == 0 {
		return err
	}
	items, err := mergeTemplates(templateMap(customWorkflows), lib)
	if err == nil {
		customWorkflows = items
	}
	return err
}

// CLI operations read fresh snapshots without mutating TUI globals.
func templateSnapshot(dir string, incoming map[string]string) ([]workflow, map[string]string, error) {
	prefs, err := readTemplates(filepath.Join(dir, "tui.toml"), true, true)
	if err != nil {
		return nil, nil, err
	}
	lib, err := readTemplates(filepath.Join(dir, templateFile), false, true)
	if err != nil {
		return nil, nil, err
	}
	items, err := mergeTemplates(prefs, lib, incoming)
	if err != nil {
		return nil, nil, err
	}
	for name, guide := range incoming {
		lib[name] = guide
	}
	return items, lib, nil
}

// ListTemplates returns the sorted custom workflows visible in F5.
func ListTemplates() ([]string, error) {
	dir, err := templateDir()
	if err != nil {
		return nil, err
	}
	items, _, err := templateSnapshot(dir, nil)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	return names, nil
}

// ImportTemplates confirms the exact decoded prompts, never reopening the
// source after confirmation. Recheck collisions under a directory lock.
func ImportTemplates(path string, confirm func(string) bool) error {
	dir, err := templateDir()
	if err != nil {
		return err
	}
	incoming, err := readTemplates(path, false, false)
	if err != nil {
		return err
	}
	if _, _, err = templateSnapshot(dir, incoming); err != nil {
		return err
	}
	data, err := encodeTemplates(incoming)
	if err != nil {
		return err
	}
	if confirm == nil || !confirm(string(data)) {
		return errors.New(tr("已取消导入", "Import cancelled"))
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	_, lib, err := templateSnapshot(dir, incoming)
	if err != nil {
		return err
	}
	return writeTemplates(filepath.Join(dir, templateFile), lib, true)
}

func ExportTemplates(path string) error {
	dir, err := templateDir()
	if err != nil {
		return err
	}
	items, _, err := templateSnapshot(dir, nil)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return errors.New(tr("没有可导出的自定义模板", "No custom templates to export"))
	}
	// Export must not implicitly install a library or create preferences.
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	if config, err := os.Stat(dir); err == nil && os.SameFile(parent, config) {
		switch strings.ToLower(filepath.Base(path)) {
		case templateFile, "tui.toml", "defaults.toml":
			return errors.New(tr("不能导出到配置文件", "Cannot export to a configuration file"))
		}
	}
	return writeTemplates(path, templateMap(items), false)
}

func encodeTemplates(m map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(templateDocument{m}); err != nil {
		return nil, err
	}
	if buf.Len() > templateLimit {
		return nil, errors.New(tr("模板库超过 64 KiB", "Library exceeds 64 KiB"))
	}
	return buf.Bytes(), nil
}

func writeTemplates(path string, m map[string]string, replace bool) error {
	data, err := encodeTemplates(m)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".templates-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	// Link publishes the complete file only if the destination is still absent.
	return os.Link(f.Name(), path)
}
