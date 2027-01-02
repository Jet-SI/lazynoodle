package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

var palettes = []string{"", "ocean", "ember", "contrast"}
var keyNames = []string{"new", "logs", "search", "diff", "previous", "next", "help"}

// Install the transparent default before file preferences and palettes override it.
func init() {
	selectedRow = selectedRowStyle
}

// Managed bindings override only the corresponding action in tui.toml.
func (d Defaults) mergedKeys(in map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for k, base := range in {
		for i, name := range keyNames {
			if base == defaults[name] && d.Keys[i] == "" {
				out[k] = base
			}
		}
	}
	for i, name := range keyNames {
		k := d.Keys[i]
		if k == "" {
			continue
		}
		base := defaults[name]
		if len(k) != 1 || k[0] < 33 || k[0] > 126 || out[k] != "" || (k != base && strings.Contains("0123456789RVfztwqpnljkhgGmcxed[]/+?=`", k)) {
			return nil, fmt.Errorf(tr("按键冲突 · %s", "Key conflict · %s"), name)
		}
		out[k] = base
	}
	return out, nil
}

func (d Defaults) ApplyAppearance() error {
	keys, err := d.mergedKeys(bindings)
	if err != nil {
		return err
	}
	bindings = keys
	if d.Palette == "" {
		return nil
	}
	colors := map[string][4]string{"ocean": {"#56e1cb", "#7dcfff", "#153e58", "#b6e8ff"}, "ember": {"#ffd08a", "#ffab91", "#583430", "#ffcc80"}, "contrast": {"#00ff99", "#75eaff", "#272766", "#ffffff"}}[d.Palette]
	theme.Success = lipgloss.Color(colors[0])
	blue = blue.Foreground(lipgloss.Color(colors[1]))
	selectedRow = selectedRowStyle.Background(lipgloss.Color(colors[2])).Foreground(lipgloss.Color(colors[3]))
	return nil
}

func (s *settings) captureKey(k string) {
	i := s.pos - firstKeyRow
	if k == "esc" {
		s.capturing = false
		return
	}
	if k == "backspace" {
		k = ""
	} else if len(k) != 1 {
		s.notice = tr("请输入单个字符", "One printable key")
		return
	}
	d := s.d
	d.Keys[i] = k
	if _, err := d.mergedKeys(s.inherited); err != nil {
		s.notice = err.Error()
		return
	}
	s.d = d
	s.capturing = false
}
func (s settings) displayKey(i int) string {
	if v := s.d.Keys[i]; v != "" {
		return v
	}
	base := defaults[keyNames[i]]
	for key, b := range s.inherited {
		if b == base {
			return key
		}
	}
	return base
}
func (s settings) offset() int { return max(0, s.pos-3) }
func (d Defaults) validAppearance() bool {
	_, err := d.mergedKeys(nil)
	return err == nil && slices.Contains(palettes, d.Palette)
}
