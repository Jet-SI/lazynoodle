package tui

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestReportLinesTableAlignment(t *testing.T) {
	body := "|名称|说明|计数|\n|:---|:---:|---:|\n|**中文**|非常长的说明文字|7|\n|A|`a|b`|123|\n尾声"
	lines := reportLines(body, 18)
	var desc string
	for i, line := range lines {
		plain := ansi.Strip(line)
		if i == 1 || i == len(lines)-1 {
			continue
		}
		cols := strings.Split(plain, " │ ")
		if len(cols) != 3 || ansi.StringWidth(cols[0]) != 4 || ansi.StringWidth(cols[1]) != 4 || ansi.StringWidth(cols[2]) != 4 {
			t.Fatalf("misaligned row %q", plain)
		}
		if i == 2 && (cols[0] != "中文" || cols[2] != "   7") {
			t.Fatalf("alignment: %q", plain)
		}
		if i > 1 {
			desc += strings.TrimSpace(cols[1])
		}
	}
	if desc != "非常长的说明文字a|b" || lines[len(lines)-1] != "尾声" {
		t.Fatal(lines)
	}
}

func TestReportLinesInline(t *testing.T) {
	lines := reportLines("## 报告 job_run_id\n**重点** *斜体* _强调_ [说明](https://example.org) `**原文**`", 80)
	if len(lines) != 2 || ansi.Strip(lines[0]) != "报告 job_run_id" || ansi.Strip(lines[1]) != "重点 斜体 强调 说明 (https://example.org) **原文**" {
		t.Fatal(lines)
	}
	for _, s := range lines {
		if s == ansi.Strip(s) {
			t.Errorf("missing style: %q", s)
		}
	}
}

func TestReportLinesFences(t *testing.T) {
	code := "func main() { println(\"你好\") }"
	lines := reportLines("```go\n"+code+"\n```", 7)
	got := strings.Join(lines, "")
	if ansi.Strip(got) != code || !strings.Contains(got, "\x1b[38;5;") {
		t.Fatalf("highlighted code: %q", got)
	}
	raw := "  **原样** | `a`"
	if got := strings.Join(reportLines("```unknown-language\n"+raw, 4), ""); got != raw {
		t.Fatalf("fallback: %q", got)
	}
}

func TestReportLinesWidthAndANSI(t *testing.T) {
	body := "# 测试👩‍💻\n\x1b[2J**中文超长强调**\n甲|乙|丙\n---|---|---\n一二三|a\\|b|👋\n```go\n/* 跨行\n注释 */\n```"
	sgr := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for width := 0; width < 32; width++ {
		for _, line := range reportLines(body, width) {
			if !utf8.ValidString(line) || ansi.StringWidth(line) > width || sgr.ReplaceAllString(line, "") != ansi.Strip(line) {
				t.Fatalf("width %d: %q", width, line)
			}
			codes := sgr.FindAllString(line, -1)
			if len(codes) > 0 && codes[len(codes)-1] != "\x1b[0m" {
				t.Fatalf("style leak: %q", line)
			}
		}
	}
}
