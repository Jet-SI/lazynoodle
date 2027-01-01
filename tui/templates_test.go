package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func templateFixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestTemplatesMergeAndExport(t *testing.T) {
	old, lang, r, b := customWorkflows, PreferredLanguage, routes, bindings
	defer func() { customWorkflows, PreferredLanguage, routes, bindings = old, lang, r, b }()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	dir := filepath.Join(root, "lazynoodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	pref := filepath.Join(dir, "tui.toml")
	const original = "language='zh'\n[workflows]\nBeta='legacy'"
	templateFixture(t, pref, original)
	if err := LoadPreferences(); err != nil {
		t.Fatal(err)
	}
	if err := LoadTemplates(); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "in.toml")
	lib := filepath.Join(dir, templateFile)
	templateFixture(t, src, "[workflows]\nAlpha=\"first\\nsecond\"")
	if err := ImportTemplates(src, func(string) bool {
		templateFixture(t, src, "[workflows]\nAlpha='changed'")
		templateFixture(t, lib, "[workflows]\nGamma='concurrent'")
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if err := LoadTemplates(); err != nil {
		t.Fatal(err)
	}
	want := []workflow{{"Alpha", "first\nsecond"}, {"Beta", "legacy"}, {"Gamma", "concurrent"}}
	if !slices.Equal(customWorkflows, want) {
		t.Fatal(customWorkflows)
	}
	team := newTeam("test")
	for range builtinCount {
		team.cycleWorkflow()
	}
	if team.Custom != want[0] {
		t.Fatal(team.Custom)
	}
	if data, err := os.ReadFile(pref); err != nil || string(data) != original {
		t.Fatal(err, string(data))
	}
	if data, err := os.ReadFile(lib); err != nil || strings.Contains(string(data), "Beta") {
		t.Fatal(err, string(data))
	}
	dst := filepath.Join(root, "out.toml")
	if err := ExportTemplates(dst); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{lib, dst} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info, err)
		}
	}
	if data, err := os.ReadFile(dst); err != nil || strings.Contains(string(data), "language") || !strings.Contains(string(data), "legacy") {
		t.Fatal(err, string(data))
	}
	templateFixture(t, dst, "keep")
	if ExportTemplates(dst) == nil {
		t.Fatal("overwrote export")
	}
	if data, _ := os.ReadFile(dst); string(data) != "keep" {
		t.Fatal(string(data))
	}
	templateFixture(t, lib, "[workflows]\nBeta='collision'")
	customWorkflows = []workflow{want[1]}
	if LoadTemplates() == nil || !slices.Equal(customWorkflows, want[1:2]) {
		t.Fatal(customWorkflows)
	}
}

func TestTemplatesRejectUnsafeInput(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	path := filepath.Join(root, "source")
	reject := func(file string) {
		t.Helper()
		if err := ImportTemplates(file, func(string) bool { t.Fatal("unexpected confirmation", file); return true }); err == nil {
			t.Fatal(file)
		}
	}
	reject(root)
	link := filepath.Join(root, "link")
	templateFixture(t, path, "[workflows]\nA='valid'")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	reject(link)
	for _, data := range []string{
		"",
		"[workflows]",
		"language='en'\n[workflows]\nA='valid'",
		"[workflows]\nA=1",
		"[workflows]\nA=' '",
		"[workflows]\nA='a'\nA='b'",
		`[workflows]
A="\u001b[31minjection"`,
		`[workflows]
A="\u202Ehidden"`,
		"[workflows]\n' bad'='x'",
		"[workflows]\n" + strings.Repeat("x", 65) + "='x'",
		"[workflows]\nA='" + strings.Repeat("x", 2049) + "'",
		"[workflows]\nA='x'\n#" + strings.Repeat("x", templateLimit),
	} {
		templateFixture(t, path, data)
		reject(path)
	}
	dir := filepath.Join(root, "lazynoodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	templateFixture(t, filepath.Join(dir, "tui.toml"), "[workflows]\nA='legacy'")
	templateFixture(t, path, "[workflows]\nA='collision'")
	reject(path)
	data := "[workflows]\n"
	for i := range 16 {
		data += fmt.Sprintf("T%d='x'\n", i)
	}
	templateFixture(t, path, data)
	reject(path)
	if _, err := os.Stat(filepath.Join(dir, templateFile)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestTemplatesPreventConflictingWrites(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	dir := filepath.Join(root, "lazynoodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "source.toml")
	lib := filepath.Join(dir, templateFile)
	yes := func(string) bool { return true }
	for _, content := range []string{"[workflows]\n'Release audit'='not read only'", "[Workflows]\nx='alias'", "[workflows]\n'发版检查'='bad'"} {
		templateFixture(t, src, content)
		if ImportTemplates(src, yes) == nil {
			t.Fatal(content)
		}
	}
	templateFixture(t, src, "[workflows]\nA='new'")
	const other = "[workflows]\nA='other'"
	if err := ImportTemplates(src, func(string) bool {
		templateFixture(t, lib, other)
		return true
	}); err == nil {
		t.Fatal("missed concurrent conflict")
	}
	if data, err := os.ReadFile(lib); err != nil || string(data) != other {
		t.Fatal(err, string(data))
	}
	if ExportTemplates(filepath.Join(dir, "tui.toml")) == nil {
		t.Fatal("created preferences")
	}
	link := filepath.Join(root, "linked.toml")
	if err := os.Symlink(lib, link); err != nil {
		t.Fatal(err)
	}
	if ExportTemplates(link) == nil {
		t.Fatal("replaced symlink")
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 3 {
		t.Fatal(files, err)
	}
}
