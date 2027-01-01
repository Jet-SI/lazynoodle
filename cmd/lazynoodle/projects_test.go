package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectsOptions(t *testing.T) {
	t.Setenv("LAZYNOODLE_LANG", "zh")
	opt, err := parseProjects(nil)
	if err != nil || opt.dir != "." || opt.lang != "zh" {
		t.Fatal(opt, err)
	}
	for _, args := range [][]string{{"my dir", "--lang", "en"}, {"--lang=en", "my dir"}} {
		opt, err = parseProjects(args)
		if err != nil || opt.dir != "my dir" || opt.lang != "en" {
			t.Fatal(opt, err)
		}
	}
	for _, args := range [][]string{{"a", "b"}, {"--lang", "bad"}, {"a", "--lang"}, {"--apply"}, {"--v2"}, {"my dir", "--v2=false"}} {
		if runProjects(args) == nil {
			t.Fatal(args)
		}
	}
}

func TestNoteProject(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	noteProject(t.TempDir())
	if _, err := os.Stat(filepath.Join(dir, "lazynoodle", "projects.json")); err != nil {
		t.Fatal(err)
	}
}

func TestProjectResourceOptions(t *testing.T) {
	opt, err := parseProjects([]string{"--usage", "daily.json", "workspace", "--accounts", "limits.json", "--openfactory", "tasks.json"})
	if err != nil || opt.dir != "workspace" || opt.usage != "daily.json" || opt.accounts != "limits.json" || opt.snapshot != "tasks.json" {
		t.Fatal(opt, err)
	}
}
