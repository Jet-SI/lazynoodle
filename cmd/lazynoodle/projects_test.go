package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectsOptions(t *testing.T) {
	t.Setenv("LAZYNOODLE_LANG", "zh")
	opt, err := parseProjects(nil)
	if err != nil || opt.dir != "." || opt.lang != "zh" || opt.layoutSet {
		t.Fatal(opt, err)
	}
	for _, args := range [][]string{{"my dir", "--lang", "en", "--v2"}, {"--lang=en", "my dir", "--v2"}, {"--v2", "--lang", "en", "my dir"}} {
		opt, err = parseProjects(args)
		if err != nil || opt.dir != "my dir" || opt.lang != "en" || !opt.layoutSet || !opt.studio {
			t.Fatal(opt, err)
		}
	}
	for _, args := range [][]string{{"a", "b"}, {"--lang", "bad"}, {"a", "--lang"}, {"--apply"}} {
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
