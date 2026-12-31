package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTaskDialogShowsActiveProvider(t *testing.T) {
	oldProviders, oldEnglish := providers, english
	defer func() {
		providers = oldProviders
		english = oldEnglish
	}()

	cases := []struct {
		provider string
		english  bool
		width    int
		want     string
	}{
		{"claude", false, 80, "新建任务 · 执行者 claude"},
		{"codex", true, 80, "New task · codex"},
		{"agy", false, 34, "新建任务 · 执行者 agy"},
	}
	for _, tc := range cases {
		providers = []string{tc.provider, "other"}
		english = tc.english
		w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
		w.width, w.height = tc.width, 24
		w.taskEditor.OpenNew()
		plain := ansi.Strip(w.taskScreen())
		if !strings.Contains(plain, tc.want) {
			t.Fatalf("provider %s english %v width %d: missing %q in %q", tc.provider, tc.english, tc.width, tc.want, plain)
		}
		if !strings.Contains(plain, tc.provider) {
			t.Fatalf("provider field missing %s", tc.provider)
		}
	}
}
