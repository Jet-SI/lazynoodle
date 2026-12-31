package tui

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

const reportReset = "\x1b[0m"

var (
	reportHeading = regexp.MustCompile("^ {0,3}#{1,6} +")
	reportSpan    = regexp.MustCompile("`[^`]+`|" + `\[[^]]+\]\([^)]+\)|\*\*[^*]+\*\*|\b__[^_]+__\b|\*[^*]+\*|\b_[^_]+_\b`)
	reportDivider = regexp.MustCompile(`^:?-+:?$`)
	reportPipe    = regexp.MustCompile("`[^`]*`|" + `\\\||\|`)
)

func reportLines(body string, width int) []string {
	if width <= 0 {
		return nil
	}
	// Only the renderer and highlighter may introduce terminal commands.
	body = strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, ansi.Strip(strings.ReplaceAll(body, "\t", "    ")))
	lines := strings.Split(body, "\n")
	var out []string
	for i := 0; i < len(lines); {
		line := lines[i]
		i++
		if lang, ok := parseFenceOpen(line); ok {
			start := i
			for i < len(lines) && strings.TrimSpace(lines[i]) != "```" {
				i++
			}
			code := highlightCode(strings.Join(lines[start:i], "\n"), lang)
			out = append(out, reportWrap(code, width)...)
			if i < len(lines) {
				i++
			}
			continue
		}
		if i < len(lines) && strings.Contains(line, "|") && strings.Contains(lines[i], "-") {
			header, align := reportCells(line), reportCells(lines[i])
			if len(header) > 1 && len(header) == len(align) && reportDividers(align) {
				rows := [][]string{header}
				i++
				for i < len(lines) && strings.Contains(lines[i], "|") {
					row := reportCells(lines[i])
					if len(row) != len(header) {
						break
					}
					rows = append(rows, row)
					i++
				}
				out = append(out, reportTable(rows, align, width)...)
				continue
			}
		}
		base := ""
		if loc := reportHeading.FindStringIndex(line); loc != nil {
			base = "\x1b[1;36m"
			line = line[loc[1]:]
		}
		out = append(out, reportWrap(reportInline(line, base), width)...)
	}
	return out
}

func reportInline(line, base string) string {
	text := reportSpan.ReplaceAllStringFunc(line, func(s string) string {
		end := reportReset + base
		switch s[0] {
		case '`':
			return "\x1b[33m" + s[1:len(s)-1] + end
		case '[':
			label, url, _ := strings.Cut(s[1:len(s)-1], "](")
			if label == url {
				return "\x1b[4;36m" + label + end
			}
			return "\x1b[4;36m" + label + end + " (" + url + ")"
		default:
			if s[0] == s[1] {
				return "\x1b[1m" + s[2:len(s)-2] + end
			}
			return "\x1b[3m" + s[1:len(s)-1] + end
		}
	})
	if base != "" {
		return base + text + reportReset
	}
	return text
}

// Close and replay active SGR sequences so each physical line can be
// scrolled independently or padded next to another table cell.
func reportWrap(text string, width int) []string {
	var lines []string
	var line strings.Builder
	active := ""
	used := 0
	flush := func() {
		if active != "" {
			line.WriteString(reportReset)
		}
		lines = append(lines, line.String())
		line.Reset()
		used = 0
	}
	for len(text) > 0 {
		seq, w, n, _ := ansi.DecodeSequence(text, 0, nil)
		text = text[n:]
		if seq == "\n" {
			flush()
			line.WriteString(active)
			continue
		}
		if strings.HasPrefix(seq, "\x1b[") {
			if seq == reportReset || seq == "\x1b[m" {
				active = ""
			} else {
				active += seq
			}
		}
		if w > width {
			seq, w = "?", 1
		}
		if used+w > width {
			flush()
			line.WriteString(active)
		}
		line.WriteString(seq)
		used += w
	}
	flush()
	return lines
}

func reportCells(line string) []string {
	line = strings.TrimSpace(line)
	var cells []string
	start := 0
	for _, p := range reportPipe.FindAllStringIndex(line, -1) {
		if line[p[0]] != '|' {
			continue
		}
		if p[0] > 0 {
			cells = append(cells, strings.TrimSpace(line[start:p[0]]))
		}
		start = p[1]
	}
	if start < len(line) {
		cells = append(cells, strings.TrimSpace(line[start:]))
	}
	return cells
}

func reportDividers(cells []string) bool {
	for _, cell := range cells {
		if !reportDivider.MatchString(cell) {
			return false
		}
	}
	return true
}

func reportTable(rows [][]string, align []string, width int) []string {
	n := len(align)
	want := make([]int, n)
	for r, row := range rows {
		base := ""
		if r == 0 {
			base = "\x1b[1m"
		}
		for c, s := range row {
			row[c] = reportInline(strings.ReplaceAll(s, `\|`, "|"), base)
			want[c] = max(want[c], ansi.StringWidth(row[c]))
		}
	}
	// Reserve room for a wide glyph per column, reducing padding first.
	sep := " │ "
	if width < 2*n+3*(n-1) {
		sep = "│"
	}
	remaining := width - 2*n - ansi.StringWidth(sep)*(n-1)
	var out []string
	if remaining < 0 {
		for _, row := range rows {
			out = append(out, reportWrap(strings.Join(row, " │ "), width)...)
		}
		return out
	}
	widths := make([]int, n)
	for c := range widths {
		widths[c] = 2
	}
	for remaining > 0 {
		before := remaining
		for c, w := range widths {
			if w < want[c] && remaining > 0 {
				widths[c]++
				remaining--
			}
		}
		if remaining == before {
			break
		}
	}
	for r, row := range rows {
		cells := make([][]string, n)
		height := 0
		for c, s := range row {
			cells[c] = reportWrap(s, widths[c])
			height = max(height, len(cells[c]))
		}
		for h := 0; h < height; h++ {
			var b strings.Builder
			for c, parts := range cells {
				if c > 0 {
					b.WriteString(sep)
				}
				s := ""
				if h < len(parts) {
					s = parts[h]
				}
				pad := widths[c] - ansi.StringWidth(s)
				left := 0
				if strings.HasSuffix(align[c], ":") {
					left = pad
					if strings.HasPrefix(align[c], ":") {
						left /= 2
					}
				}
				b.WriteString(strings.Repeat(" ", left))
				b.WriteString(s)
				b.WriteString(strings.Repeat(" ", pad-left))
			}
			out = append(out, b.String())
		}
		if r == 0 {
			rule := make([]string, n)
			for c, w := range widths {
				rule[c] = strings.Repeat("─", w)
			}
			out = append(out, strings.Join(rule, strings.NewReplacer(" ", "─", "│", "┼").Replace(sep)))
		}
	}
	return out
}
