package tui

var english bool

func SetEnglish(enabled bool) { english = enabled }
func tr(zh, en string) string {
	if english {
		return en
	}
	return zh
}
