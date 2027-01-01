package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplatesCommand(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("LAZYNOODLE_LANG", "en")
	var out bytes.Buffer
	run := func(input string, args ...string) error {
		out.Reset()
		return templatesCommand(args, strings.NewReader(input), &out)
	}
	for _, args := range [][]string{nil, {"list", "extra"}, {"import"}, {"export"}, {"remove", "X"}} {
		if run("", args...) == nil {
			t.Fatal(args)
		}
	}
	src := "../../examples/workflows/starter.toml"
	for _, input := range []string{"", "\n", "no\n", "y\n", "yes"} {
		if run(input, "import", src) == nil || !strings.Contains(out.String(), "synthetic fixtures") {
			t.Fatal(input, out.String())
		}
		if _, err := os.Stat(filepath.Join(root, "lazynoodle")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if err := run("确认\n", "--lang", "zh", "import", src); err != nil || !strings.Contains(out.String(), "已导入") {
		t.Fatal(err, out.String())
	}
	if err := run("", "list"); err != nil || out.String() != "Migration rehearsal\nPerformance baseline\n接口兼容性\n文档核对\n" {
		t.Fatal(err, out.String())
	}
	dst := filepath.Join(root, "copy.toml")
	if err := run("", "export", dst); err != nil {
		t.Fatal(err)
	}
	if err := run("yes\n", "import", dst); err == nil || !strings.Contains(err.Error(), "Duplicate") {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := run("yes\n", "import", dst); err != nil || !strings.Contains(out.String(), "Templates imported") {
		t.Fatal(err, out.String())
	}
}
