package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"lazynoodle/tui"
)

// args starts with list, import or export, after the templates subcommand.
func runTemplates(args []string) error {
	return templatesCommand(args, os.Stdin, os.Stdout)
}

func templatesCommand(args []string, in io.Reader, out io.Writer) error {
	lang := os.Getenv("LAZYNOODLE_LANG")
	if len(args) >= 2 && args[0] == "--lang" {
		lang, args = args[1], args[2:]
	}
	en, err := language(lang)
	if err != nil {
		return err
	}
	tui.SetEnglish(en)
	msg := func(zh, english string) string {
		if en {
			return english
		}
		return zh
	}
	usage := msg("用法", "Usage") + " lazynoodle templates [--lang en|zh|auto] list | import FILE | export FILE"
	switch {
	case wantsHelp(args):
		_, err = fmt.Fprintln(out, usage)
	case len(args) == 1 && args[0] == "list":
		names, err := tui.ListTemplates()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			_, err = fmt.Fprintln(out, msg("暂无自定义模板", "No custom templates"))
			return err
		}
		for _, name := range names {
			if _, err = fmt.Fprintln(out, name); err != nil {
				return err
			}
		}
	case len(args) == 2 && args[0] == "import":
		err = tui.ImportTemplates(args[1], func(preview string) bool {
			_, err := fmt.Fprintln(out, preview, msg("请检查规划提示词。输入 yes 或 确认 导入：", "Review these planner prompts. Type yes to import:"))
			if err != nil {
				return false
			}
			line, err := bufio.NewReader(io.LimitReader(in, 64)).ReadString('\n')
			answer := strings.TrimSpace(line)
			return err == nil && (answer == "yes" || answer == "确认")
		})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, msg("模板已导入", "Templates imported"))
	case len(args) == 2 && args[0] == "export":
		if err = tui.ExportTemplates(args[1]); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, msg("模板已导出", "Templates exported"))
	default:
		return errors.New(usage)
	}
	return err
}
