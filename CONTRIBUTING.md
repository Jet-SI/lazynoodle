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
