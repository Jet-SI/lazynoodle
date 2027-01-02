<p align="center"><img alt="LazyNoodle" width="76" src="docs/logo.svg"></p>

# LazyNoodle

[English](README.md) · [下载](https://github.com/Jet-SI/lazynoodle/releases) · [参与贡献](CONTRIBUTING.md) · [截图](docs/workflow-zh.png)

**在一个终端里看多个编程 Agent 的进度、定位异常、审核 Git 差异。**

LazyNoodle 是为 [Noodle](https://github.com/poteto/noodle) 做的开源终端看板，操作方式参考 Lazygit。工作流图能标出哪个任务长时间没有输出。选中待审任务，就能查看对应工作树的改动。

**[v3.0 · Agent Factory](docs/agent-factory.md#中文)**　在 Team 分工预览按 **a**，核对模型备选、独立并发和失败接续策略。最终合并仍由你确认。

```sh
brew install Jet-SI/tap/lazynoodle
lazynoodle demo --lang zh
```

**离线试一遍**　按 **F8**（窄屏按 **8**）查看 Codex 静默了多久。按 **Esc → 5 → d** 查看示例差异。演示使用模拟数据，无需安装 Noodle 或登录模型账号，不会派发任务。

![示例任务的工作流、浮窗和代码差异](docs/demo.gif)

[连接真实项目](#在项目中启动) · [离线操作指南](#离线体验) · [查看账号用量](docs/usage.gif)

## 安装

macOS 和 Linux 用户可以使用上面的 Homebrew 命令。如果 Homebrew 提示需要信任，请先检查 [配方](https://github.com/Jet-SI/homebrew-tap/blob/main/Formula/lazynoodle.rb)。确认后运行 `brew trust --formula jet-si/tap/lazynoodle`，再重试安装。

也可以在 [Releases](https://github.com/Jet-SI/lazynoodle/releases) 下载 macOS 或 Linux 对应架构的压缩包，用 `shasum -a 256` 对照 checksums.txt 检查。源码构建需要 Go 1.25 或更高版本。

```sh
go build -o bin/lazynoodle ./cmd/lazynoodle
bin/lazynoodle --version
```

## 在项目中启动

安装 [Noodle](https://github.com/poteto/noodle#install)、Git、lsof 和计划使用的 Agent，在可信 Git 仓库根目录运行

```sh
lazynoodle up --lang zh
```

请先创建初始提交并保持工作区干净。首次运行可确认创建手动队列，优先选择 Codex，其次 Claude。启动调度器需要单独确认，可能派发真实任务并产生费用。退出会停止本次启动的调度器，已在线的调度器继续运行。连接无法核实审核能力的调度器时，可以查看任务，不能派发新任务。

只创建配置用 `lazynoodle init`。恢复上次在线项目用 `lazynoodle resume`。运行 `lazynoodle check-update` 主动查询 GitHub，日常启动只看本机缓存。

[启动说明](docs/bootstrap.md) · [实际工作流](docs/workflows.md) · [更新记录](CHANGELOG.md)

[本地验收](docs/verification.md#中文说明)，在人工合并前核对当前提交的测试结果。

[工单池 · b → n](docs/work.md#中文说明) · 约定修改范围、独立审核和返工上限。

## 离线体验

```sh
lazynoodle demo --lang zh
```

按 **1** 查看工作台的运行指示，按 **2** 查看工作流动效。真实看板只在观察到运行中的任务完成或失败时短暂显示 ✓ 或 ×。额度刷新时百分比立即更新，条形在半秒内过渡。设置 `LAZYNOODLE_MOTION=off` 可关闭动效。

在运行中的 Agent 节点按 **i → s**，输入示例指令并回车。用 **i → p → Enter** 暂停派发，选中「4 · 集成验证」，按 **i → r → Enter** 改派，再按 **i → p → Enter** 恢复。所有操作只影响本次演示。

在工作流按 **a** 查看三个并行 Agent 的活动和等待它们完成的集成验证任务。按 **Esc** 返回拓扑。在演示拓扑按 **r** 模拟 Codex 恢复输出，再按一次恢复静默告警。

按 **F8**（紧凑布局可按 **8**）查看 Codex 已有 2 分 35 秒没有新输出的告警，按 **Esc** 返回。按 **5** 进入审核，再按 **d** 查看示例差异。按 **Esc** 返回，按 **q** 退出。演示使用示例数据，无需安装 Noodle 或 Agent，不会派发任务。重定向输出时只打印一帧。

## 首次启动

| `lazynoodle welcome` | `lazynoodle settings` |
| --- | --- |
| ![欢迎页选中「初始化或启动」](docs/welcome-zh.png) | ![语言、主题、Agent 和模型偏好](docs/settings-zh.png) |

在没有 `.noodle.toml` 的目录里直接运行 `lazynoodle`，交互终端会打开向导。随时运行 `lazynoodle welcome` 可重新打开。显式指定 `--project-dir` 会跳过向导。

按 **3** 只读检查，按 **4** 初始化或启动。在诊断报告中按 **u** 可沿用当前路径进入启动向导。

- 按 **1** 进入离线演示，按 **q** 返回向导。
- 按 **2** 输入已启动调度器的可信项目目录。连接失败后按 **d** 检查同一路径。
- 按 **3** 只读检查环境，留空则检查当前目录。按 **c** 核对路径，再按 **Enter** 连接。

偏好设置可离线打开。看板内按 **F9**，窄屏按 **9**。选好语言、主题、备用 Agent 和模型后按 **s** 保存，下次启动生效。详见[偏好与项目配置的优先级](docs/guide.md#preferences--个性化)。

连接真实项目之前，请单独[安装 Noodle 并配置项目](https://github.com/poteto/noodle#install)。只需安装计划使用的执行者。

## 多项目管理

```sh
lazynoodle projects ~/Project --lang zh
```

按 **1–4** 或 **Tab** 切换项目、工单、待审与告警、活跃会话。按 **Enter** 定位到对应的 Noodle 任务，审批仍需手动确认。离线项目不显示实时任务。会话状态来自调度器，不能据此判断账号是否可用。

`lazynoodle projects ~/Project --json` 可单次导出状态，包含收藏与最近项目。输出保留路径和 ID，省略提示词与任务正文。要加入 [OpenFactory](https://github.com/AgentlyLabs/OpenFactory/tree/v1.35.0) 待办，请将 `openfactory needs --json` 保存到私有文件，启动项目中心时追加 `--openfactory 文件路径`。仅读取 v1 的 `needs` 数组，文件上限 8 MiB。标有 **OF** 的待办只供查看。

在仓库根目录用模拟数据预览套餐额度和每日 Token 用量。

```sh
lazynoodle projects --accounts examples/openfactory/accounts.json --usage examples/openfactory/usage.json
```

[查看用量页截图](docs/usage.png) · [观看账号切换演示](docs/usage.gif)

提供任一文件即可打开 **5 用量**。按 **←/→** 切换查看账号，**↑/↓** 滚动。真实数据可使用同一环境下的 OpenFactory `accounts --json` 和 `usage --json` 私有导出文件。按账号名称精确匹配，仅显示有记录的日期，条形长度以当前账号的单日峰值为基准。此视图不会登录、切换执行账号或实时同步，不能与 LazyNoodle 的 `--json` 联用。

在 **3 待办** 或 **5 用量** 按 **r** 重读对应的本地文件。按 **w** 开关每 15 秒自动刷新，默认关闭。两个页面分别设置，切换页面后仍生效。时间取文件的本地修改时间，同时提供额度和用量时取较早者。任一资源文件读取或校验失败，整组保留上次成功的数据。刷新不会运行 OpenFactory，只有更新导出文件后才能看到新数据。

**额度预估**　用量页根据已用百分比的平均增长速度，估算下次重置前可能用尽额度的本地时间。仅适用于已登录账号、名称唯一且重置时间为 RFC 3339 格式的额度窗口。至少需要 3 条样本，跨度不小于 10 分钟，且用量至少上升两次。采样时间取额度文件的修改时间，重复读取不会增加样本。请使用新导出的文件，避免重新保存旧数据。

每分钟最多保留一条记录，只使用最近一小时的数据，最新记录不能超过 15 分钟。用量下降、套餐或重置时间改变、资源读取失败都会重新采样。历史只保留在当前会话。没有显示预计时间可能意味着样本不足，或按当前速度不会在重置前用尽，不能据此保证额度充足。

通过[多账号路由](docs/account-routing.md)预览 Codex 或 Claude 的执行账号、指定账号或按剩余额度选择。默认不启用。
使用 `projects --routes FILE` 进入用量面板，按 **e** 编辑账号目录并预览路由。首次新建文件时同时传入 `--accounts FILE`。

按 **s** 收藏，按 **Enter** 打开在线项目。**F5** 可预览依赖分组、逐节点指定模型、重试符合条件的失败节点。按 **F10** 查看近七天用量，在日志按 **t** 筛选工具调用，在差异中按 **/** 过滤改动。

[编排、主题、GitHub 草稿和自定义执行者](docs/v1.3.md) · [模板导入导出](docs/templates.md) · [工作流示例仓库](https://github.com/Jet-SI/lazynoodle-workflows)

## 连接项目

还没配置项目时，运行 `lazynoodle guide --lang zh` 查看离线入门说明。连接后按 **F1** 了解从创建任务到检查交付的步骤。

在项目根目录运行 `lazynoodle doctor` 可只读检查本地工具、配置、调度器连接和会话用量。按 `1` 查看健康度和上报覆盖率。未上报的费用保留为未知。

需要 Git、lsof 和项目根目录的 `.noodle.toml`。在已初始化且可信的项目中启动 `noodle start`，这可能调度真实任务。然后在另一个终端进入同一目录。

```sh
lazynoodle --lang zh
```

看板连接已运行的本机服务，不会安装 Agent 或启动第二个调度器。可用 `LAZYNOODLE_LANG=zh` 指定语言，或用 `--lang auto` 跟随环境。任务正文与日志保留原文。

看板包含工作台、工作流、实验室、知识库和审核。按 **1–5** 切换工作区，按 **Ctrl+P** 打开命令面板，按 **n** 选择任务模式。窄屏终端自动适配，触控操作与尺寸说明见[操作指南](docs/guide.md)。

| 按键 | 操作 |
|---|---|
| F1 / ? | 快速入门 / 快捷键表。Tab 在两者之间切换，Esc 返回看板。 |
| 1 / 2 / 3 / 4 / 5 | 工作台 / 工作流 / 实验室 / 知识库 / 审核 |
| Tab、Shift+Tab、[ 和 ] | 切换面板或标签 |
| → 或 Enter、← 或 Esc | 阅读详情或报告、返回列表。按 d 查看差异。 |
| ↑↓、j/k、Shift+←/→ | 上下移动、逐行选择、在同层或依赖节点间切换 |
| 节点操作 | 在线拓扑选中节点按 **i**。**s** 定向追加指令，可能重启会话。**p** 暂停或恢复 Team 后续派发。暂停后可用 **r** 改派符合条件的未开始任务。Enter 确认，Esc 取消。 |
| 团队故障恢复 | **F5** 中按 **r** 查看可重试任务和原指令。**F7** 改派或撤销，**Enter** 确认重试一次。 |
| 分配建议 | 比较当前负载和同类任务近期表现。**F7** 采用建议，再按一次撤销，核对后按 **Enter** 派发。 |
| 执行质量 | **F10 → Tab** 对比 Agent 执行成功率、人工返工率、耗时中位数和 Token 总量。按 **r** 切换每人最近 20 次或全部历史，↑↓ 和滚轮翻阅。 |
| 执行时间线 | 工作流拓扑按 **a → e** 查看启动、等待、改派和阶段结果。手机点活动页标题切换视图。「观察」表示看板看到变化的时间。 |
| 实时活动 | 工作流拓扑按 **a**，再按 **t** 切换按人查看和时间线。演示中可先在拓扑按 **r**，再查看告警解除记录。方向键、PgUp/PgDn 或滚轮翻阅，Esc 返回。每个活跃会话最多展示四条工具或测试事件，匹配的工作树最多列出三个未提交路径。测试进度以实际事件为准，连续两分钟无输出仅标记静默。 |
| Team 拓扑 | 拖动分隔线调整高度，Shift+滚轮 横移，PgUp/PgDn 翻阅正文，空格展开或收起附加的原始需求。 |
| 空格、z、+、t | 折叠历史分组或节点、紧凑布局、全屏、切换历史 |
| n、F2 | 新建任务、在编辑时切换模板 |
| F5 | 在新建任务中打开团队模式，按 Enter 请求规划，检查后再按 Enter 派发。在看板按 F5 查看进度。 |
| F6 | 查看已指定项目的状态、运行数、工单和待审数。j/k 选择，Enter 切换，Esc 返回。 |
| F8 → h | 查看历史失败和疑似写入受阻记录。Enter 打开报告，有替代执行者时按 n 新建空白任务。 |
| F7 / F4 | F7 采用执行者建议，仍需按 Enter 派发。在 F5 中按 F4 设置已上报费用阈值。 |
| F5 预览内 e / F8 | 编辑分工与依赖。看板上按 F8 查看活跃度告警，手动接管符合条件的失败任务。 |
| 团队窗口内 F3 | 请求规划前可开启自动返工。默认关闭，每项有明确写入范围的任务最多返工两轮，合并仍需人工确认。 |
| F3、F4 | 在浮窗恢复自动分配、在看板恢复草稿 |
| R、V | 复用任务、对待审分支起草交叉审核任务 |
| l、f、d | 日志、跟随输出、查看差异 |
| m、c、x | 合并、要求返工、拒绝并移除工作树，操作前需确认 |
| ?、Esc、q | 帮助、返回、退出看板 |

使用 `lazynoodle --project-dir ~/src/a --project-dir ~/src/b` 连接多个项目，按 Ctrl+O 轮换。团队模式显示真实依赖，普通模式显示任务归属。使用独立调度器时，确认派发后退出看板仍会后台运行，按 F5 后按 X 停止后续派发。交叉审核草稿需按 Enter 才会提交，审核者需要能读取指定分支。上游 Noodle v0.1.5 在监督模式下也可能自动合并。使用[托管审核流程](docs/bootstrap.md)，合并前检查实际差异。拒绝任务可能丢弃未提交的修改。

[配置与操作指南](docs/guide.md) 介绍自动分配、重试、权限和清理。

已在 macOS 使用上游 Noodle v0.1.5 和模拟执行者隔离验证初始化、派发、差异查看与人工合并。多 Agent 执行与审核使用本地 Jet 版本验证。AGY 等执行者是否可用取决于调度器。Linux 提供交叉编译产物，暂不支持 Windows。

独立项目，基于 Lauren Tan 的 Noodle，保留 [MIT 许可](LICENSE)。
