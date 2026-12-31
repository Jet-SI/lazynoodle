package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

var patchHunk = regexp.MustCompile(`^@@ -([0-9]+)(,[0-9]+)? \+([0-9]+)(,[0-9]+)? @@`)

type patchRow struct {
	text     string
	old, new string
	style    *lipgloss.Style
}

// renderPatch accepts readPatch output, including section headings and diffstats.
func renderPatch(raw string, width int) []string {
	if width <= 0 || raw == "" {
		return nil
	}
	var out []string
	var rows []patchRow
	var file string
	var old, next, added, removed, digits int
	inHunk := false

	write := func(style *lipgloss.Style, prefix, text string) {
		for _, part := range reportWrap(text, width-len(prefix)) {
			out = append(out, style.Render(prefix+part))
			prefix = strings.Repeat(" ", len(prefix))
		}
	}
	flush := func() {
		if file != "" {
			write(&titleStyle, "", fmt.Sprintf("━━ %s +%d -%d  %s", tr("文件", "File"), added, removed, file))
		}
		for _, row := range rows {
			prefix := ""
			if (row.old != "" || row.new != "") && width >= 2*digits+6 {
				prefix = fmt.Sprintf("%*s %*s  ", digits, row.old, digits, row.new)
			}
			write(row.style, prefix, row.text)
		}
		rows = rows[:0]
		file, added, removed, digits, inHunk = "", 0, 0, 0, false
	}

	for line := range strings.SplitSeq(strings.TrimSuffix(raw, "\n"), "\n") {
		line = plain(line)
		row := patchRow{text: line, style: &muted}
		switch {
		case strings.HasPrefix(line, "◆ "):
			flush()
			row.style = &titleStyle
		case strings.HasPrefix(line, "diff --git "):
			flush()
			file = strings.TrimPrefix(line, "diff --git ")
			// Collapse identical paths without splitting filenames on spaces.
			if path, ok := strings.CutPrefix(file, "a/"); ok {
				if name, dest, found := strings.Cut(path, " b/"); found && name == dest {
					file = name
				}
			}
			continue
		case strings.HasPrefix(line, "@@"):
			row.style = &blue
			inHunk = false
			if m := patchHunk.FindStringSubmatch(line); m != nil {
				a, errA := strconv.Atoi(m[1])
				b, errB := strconv.Atoi(m[3])
				old, next, inHunk = a, b, errA == nil && errB == nil
			}
		case inHunk && strings.HasPrefix(line, "\\"):
			// A missing-newline marker consumes neither side.
		case inHunk && line != "" && strings.ContainsRune(" +-", rune(line[0])):
			if line[0] != '+' {
				row.old = strconv.Itoa(old)
				old++
			}
			if line[0] != '-' {
				row.new = strconv.Itoa(next)
				next++
			}
			digits = max(digits, len(row.old), len(row.new))
			switch line[0] {
			case '+':
				row.style = &successStyle
				added++
			case '-':
				row.style = &errorStyle
				removed++
			}
		default:
			inHunk = false
		}
		rows = append(rows, row)
	}
	flush()
	return out
}
