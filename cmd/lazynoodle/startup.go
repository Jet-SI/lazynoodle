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

Run lazynoodle up in a trusted Git root to initialize and connect.
Try lazynoodle demo offline. No project, scheduler or agents required.
Set up Noodle for a new project: https://github.com/poteto/noodle#install

1. Open a trusted Git project with .noodle.toml at its root.
2. Run lazynoodle doctor to check tools and local configuration.
3. If offline, start Noodle in another terminal using the project's launcher
   or noodle start. This may dispatch real work. Skip if already running.
4. Run lazynoodle here, or lazynoodle --project-dir DIR from elsewhere.

F1  Quick start    ?  Keys    n  New task    Esc  Back    q  Quit
Quitting stops a scheduler started by lazynoodle up.
If you attached to an existing scheduler, it keeps running.`)
	}
	return strings.TrimSpace(`
LazyNoodle · 快速入门

在可信 Git 根目录运行 lazynoodle up 可引导初始化并连接。
运行 lazynoodle demo 离线体验，无需项目、调度器或执行者。
新项目请先按上游说明安装和配置 Noodle。
https://github.com/poteto/noodle#install

1. 进入可信的 Git 项目根目录，确认存在 .noodle.toml。
2. 运行 lazynoodle doctor，检查工具和本地配置。
3. 调度器离线时，在另一终端使用项目启动脚本或 noodle start。
   启动可能派发真实任务。调度器在线时请跳过。
4. 在当前终端运行 lazynoodle，或在其他目录运行 lazynoodle --project-dir DIR。

F1 入门    ? 快捷键    n 新建任务    Esc 返回    q 退出
退出看板时，由 lazynoodle up 启动的调度器会停止。
如果连接的是已有调度器，它会继续运行。`)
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

type connectionConfig struct {
	Server  struct{ Port int }
	Routing struct {
		Defaults struct{ Provider, Model string }
	}
}

func (c connectionConfig) validate(en bool) error {
	if c.Server.Port >= 0 && c.Server.Port <= 65535 {
		return nil
	}
	if en {
		return fmt.Errorf("server.port must be 1–65535, or 0 for the default")
	}
	return fmt.Errorf("server.port 应为 1–65535，或用 0 表示默认端口")
}
