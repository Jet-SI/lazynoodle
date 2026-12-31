package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestRenderPatchFiles(t *testing.T) {
	defer SetEnglish(english)
	SetEnglish(true)
	raw := `◆ Unmerged commits
 a | 2 +-
diff --git a/a b/a
--- a/a
+++ b/a
@@ -9,3 +15,3 @@
 same
--- deleted
\ No newline at end of file
+++ added
 end
@@ -40 +50 @@
-x
+y
diff --git a/新 文件 b/新 文件
--- /dev/null
+++ b/新 文件
@@ -0,0 +1 @@
+hello
◆ Untracked files (names only)
+name`
	lines := renderPatch(raw, 80)
	got := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{"━━ File +2 -2  a\n", " 9 15   same", "10     --- deleted", "   16  +++ added", "11 17   end", "40     -x", "   50  +y", "━━ File +1 -0  新 文件", "  1  +hello", "◆ Untracked files (names only)\n+name"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if lines[7] != errorStyle.Render("10     --- deleted") || lines[9] != successStyle.Render("   16  +++ added") {
		t.Errorf("unexpected change styles %q", lines)
	}
	SetEnglish(false)
	if !strings.Contains(ansi.Strip(strings.Join(renderPatch(raw, 80), "\n")), "━━ 文件 +2 -2") {
		t.Error("missing Chinese file heading")
	}
}

func TestRenderPatchNarrow(t *testing.T) {
	raw := "@@ -1 +1 @@\n+\t  中文👩‍💻e\u0301\x1b[31mred\x1b[0m\x1b]52;c;payload\a\r\x00"
	for width := 1; width <= 20; width++ {
		lines := renderPatch(raw, width)
		for _, line := range lines {
			if !utf8.ValidString(line) || ansi.StringWidth(line) > width || strings.ContainsAny(line, "\r\t\x00\a") || strings.Contains(line, "payload") || strings.Contains(line, "\x1b[31m") {
				t.Fatalf("width %d: %q", width, line)
			}
		}
		if width == 4 && ansi.Strip(strings.Join(lines, "")) != "@@ -1 +1 @@+    中文👩‍💻e\u0301red" {
			t.Fatalf("lost indentation or graphemes: %q", lines)
		}
	}
	if len(renderPatch(raw, 0)) != 0 {
		t.Error("zero width")
	}
}
