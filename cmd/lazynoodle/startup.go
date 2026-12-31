package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

func startGuide(en bool) string {
	if en {
		return strings.TrimSpace(`
LazyNoodle · Quick start

1. Open a trusted Git project with .noodle.toml at its root.
2. Run lazynoodle doctor to check tools and local configuration.
3. If offline, start Noodle in another terminal using the project's launcher
   or noodle start. This may dispatch real work. Skip if already running.
4. Run lazynoodle here, or lazynoodle --project-dir DIR from elsewhere.

F1  Quick start    ?  Keys    n  New task    Esc  Back    q  Quit
Closing the dashboard leaves the scheduler running.`)
	}
	return strings.TrimSpace(`
LazyNoodle · 快速入门

1. 进入可信的 Git 项目根目录，确认存在 .noodle.toml。
2. 运行 lazynoodle doctor，检查工具和本地配置。
3. 调度器离线时，在另一终端使用项目启动脚本或 noodle start。
   启动可能派发真实任务。调度器在线时请跳过。
4. 在当前终端运行 lazynoodle，或在其他目录运行 lazynoodle --project-dir DIR。

F1 入门    ? 快捷键    n 新建任务    Esc 返回    q 退出
退出看板后调度器会继续运行。`)
}

func readProjectConfig(root string, dst any, en bool) error {
	path := filepath.Join(root, ".noodle.toml")
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		if en {
			return fmt.Errorf("No project configuration at %q.\n%s", path, startGuide(true))
		}
		return fmt.Errorf("未找到项目配置 %q。\n%s", path, startGuide(false))
	}
	if err != nil || !fi.Mode().IsRegular() {
		if en {
			return fmt.Errorf("Cannot read %q. Check the file type and permissions.", path)
		}
		return fmt.Errorf("无法读取 %q，请检查文件类型和权限。", path)
	}
	if _, err = toml.DecodeFile(path, dst); err != nil {
		// TOML diagnostics may echo credentials or other private configuration.
		if en {
			return fmt.Errorf("Could not load %q. Check TOML syntax, field types and read access. Run lazynoodle doctor.", path)
		}
		return fmt.Errorf("无法加载 %q，请检查 TOML 语法、字段类型及读取权限。运行 lazynoodle doctor 查看诊断。", path)
	}
	return nil
}
