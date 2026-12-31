package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartupGuidance(t *testing.T) {
	d := t.TempDir()
	for _, en := range []bool{true, false} {
		var cfg struct{ Server struct{ Port int } }
		err := readProjectConfig(d, &cfg, en)
		if err == nil || !strings.Contains(err.Error(), "lazynoodle doctor") || !strings.Contains(err.Error(), "--project-dir") {
			t.Fatal(err)
		}
		path := filepath.Join(d, ".noodle.toml")
		if err := os.WriteFile(path, []byte("[server]\nport = 'SECRET123'"), 0600); err != nil {
			t.Fatal(err)
		}
		err = readProjectConfig(d, &cfg, en)
		if err == nil || strings.Contains(err.Error(), "SECRET123") || !strings.Contains(err.Error(), "TOML") {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[server]\nport = 3090"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := readProjectConfig(d, &cfg, en); err != nil || cfg.Server.Port != 3090 {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}
