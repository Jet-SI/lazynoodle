package acceptance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfile(t *testing.T) {
	dir := t.TempDir()
	path, err := Path(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := Load(path); p != nil || err != nil {
		t.Fatal(p, err)
	}
	if err = Init(path); err != nil {
		t.Fatal(err)
	}
	if Init(path) == nil {
		t.Fatal("overwrote contract")
	}
	p, err := Load(path)
	if err != nil || !p.Allows("any") {
		t.Fatal(p, err)
	}
	p.Allow = []string{"a/", "file"}
	if !p.Allows("a/file") || !p.Allows("file") || p.Allows("ab/file") || p.Allows("file2") {
		t.Fatal("scope")
	}
	for _, bad := range []string{"version=2", "version=1\nunknown=true", "version=1\nallow=['../']", "version=1\n[[checks]]\nname='oops'"} {
		if err = os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = Load(path); err == nil {
			t.Fatal(bad)
		}
	}
	if filepath.Dir(resultPath(path, "../x")) != filepath.Dir(path) {
		t.Fatal("escaped directory")
	}
	lock, err := Lock(path, "x")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err = Lock(path, "x"); err == nil {
		t.Fatal("overlapping checks")
	}
}
