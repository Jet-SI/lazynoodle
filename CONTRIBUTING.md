# Contributing · 参与贡献

Start from main. Keep changes focused and include a regression test for behavior changes. Keep both languages in sync. When reporting bugs, include the OS, terminal dimensions, client and Noodle versions, and minimal reproduction steps. Remove prompts, repository paths, credentials and private logs.

从 main 创建分支，按问题拆分提交。行为变化请补回归测试，中英文界面同步更新。反馈时请提供系统、终端尺寸、客户端和调度器版本及最小复现步骤。请勿上传私人路径、提示词、凭据和会话日志。

```sh
go test -race ./...
go vet ./...
go build -trimpath -o bin/lazynoodle ./cmd/lazynoodle
```

Use a disposable repository for controls that change state. To regenerate the demo, install agg and use a fresh cast filename.

```sh
LAZYNOODLE_CAST="$PWD/demo.cast" go test ./tui -run '^TestDemo$' -count=1
agg --font-size 16 --theme dracula demo.cast docs/demo.gif
```

Releases use VERSION and a matching v-prefixed tag. Review the checksums, verify the downloads and update the Homebrew formula after release.

## Feature contributions · 功能贡献

- Use an isolated Git fixture and synthetic sessions. Include tests for cancellation and stale state when changing dispatch or recovery. Never rely on a live provider in CI.
- Check both languages at 28×10, a portrait size and desktop width. Keep shortcuts, command menus, help and both READMEs aligned.
- For [workflow examples](examples/workflows/starter.toml), use short, reviewable planner instructions. Exercise import and export with a temporary XDG_CONFIG_HOME. Include no private prompts, executable hooks or credentials.
- For adapters, test stdin, error exits, malformed events, bounded output and sandbox flag forwarding. Document which provider protocol and runtime you tested.

改动派发或恢复时，请使用隔离 Git 仓库和模拟会话覆盖取消、过期状态。提交前检查中英文、28×10、竖屏和桌面布局，同步按键说明与文档。工作流请在临时配置目录验证导入导出。适配器需说明协议和运行环境，测试标准输入、异常退出、畸形事件、输出限制和沙箱参数传递。

## Terminal regression checks · 终端回归

```sh
go test ./tui -run 'TestBilingualViewportMatrix|TestCommandPaletteLayouts|TestArchivedFailureStaysOutOfIdleGraph'
go test ./cmd/lazynoodle -run 'TestBootstrap|TestCleanMerged'
```

The macOS and Linux CI jobs run these cases under the race detector. For layout changes, also inspect a real terminal at 42×40 and 124×31. Report language, layout and any remapped keys in the pull request.

macOS 和 Linux CI 会在竞态检测下执行这些测试。修改布局时还请在 42×40、124×31 的实际终端检查，并在 PR 中标明语言、布局和自定义按键。
