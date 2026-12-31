# LazyNoodle

[English](README.md)

[Noodle](https://github.com/poteto/noodle) 的终端看板。可以在工作流拓扑图中跟踪任务，查看日志、报告和 Git 差异，并处理审核。

## 本地运行

需要 Go 1.25 或更高版本、Git 和 lsof。先在可信项目中启动兼容的 Noodle 调度器，项目根目录应有 .noodle.toml。

```sh
go build -o bin/lazynoodle ./cmd/lazynoodle
bin/lazynoodle --project-dir /path/to/project --lang zh
```

按 **3** 看工作流，**[** 和 **]** 切换标签，**n** 新建任务，**?** 打开帮助，**Esc** 返回。**q** 只退出看板。提交任务和批准审核可能改动项目。

语言优先级依次为 --lang、环境变量 LAZYNOODLE_LANG、系统语言。可选 en、zh 或 auto。任务标题、报告和日志保留原文。

## 兼容性

客户端只连接已运行的本机服务，不安装 Agent，也不启动调度器。已在 macOS 的本地 Noodle Jet 版本验证，尚未验证上游原版兼容性。

贡献前请运行 `go test ./...` 和 `go vet ./...`。基于 Lauren Tan 的 Noodle 开发，保留 [MIT 许可](LICENSE)。
