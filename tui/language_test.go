package tui

import (
	"strings"
	"testing"
	"unicode"
)

func TestEnglishPanels(t *testing.T) {
	SetEnglish(true)
	defer SetEnglish(false)
	for _, key := range []string{"1", "2", "3", "4", "5", "n", "?"} {
		w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
		w.width, w.height = 107, 31
		press12(&w, key)
		s := w.screen()
		if strings.TrimSpace(s) == "" || strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			t.Errorf("panel %s: %s", key, s)
		}
	}
}
