# Release history · 版本记录

## v3.0.0

### Agent Factory

From the new-task form, request a Team plan with **F5 → Enter**. In the built-in plan preview, press **a** to inspect the primary and backup models, reviewers, concurrency and time limits before approving dispatch.

- Recover from a verified service failure with one bounded route switch. Inspect the original worktree and explicitly approve a read-only commit handoff when earlier work exists.
- Prioritize reviews and longer dependency chains. Replan unsent assignments within approved routes. Preserve completed work and stop on uncertain dispatch.
- Use project-local role history to assess assignments. Review approval follows the worker session and commit. Merges remain manual.

### 中文

在新任务中按 **F5 → Enter** 请求 Team 规划，在内置分工预览按 **a** 开启 Agent Factory。确认后才会派发。

- 服务故障且原工作树核验干净时可自动切换一次。有独有提交时，先核对提交，再授权备选执行者只读参考。
- 独立设置并发和时限，优先审核与较长依赖链。只在批准范围内重排未派发步骤，保留完成结果。派发状态不明时停止。
- 按项目和角色汇总执行结果，审核绑定执行会话与提交，最终合并由人确认。

[Guide · 使用指南](https://github.com/Jet-SI/lazynoodle/blob/v3.0.0/docs/agent-factory.md) · [Changes · 变更](https://github.com/Jet-SI/lazynoodle/compare/v2.5.0...v3.0.0)

## v2.5.0

### Setup and recovery

- Open `lazynoodle welcome` and choose **3** for read-only diagnostics or **4** for guided startup. From the report, **u** keeps the project path. After a startup error, **d** opens diagnostics. Setup checks skills and providers before asking to start.
- Managed startup resolves project symlinks and explains incompatible Noodle versions. It still requires stock v0.1.5.
- **F8** distinguishes quiet sessions from stalled ones and suggests what to check for rate limits, quota, sign-in, connectivity, service outages and context limits. On eligible failed Team steps, **Enter** or **Switch** previews reassignment. Confirm separately to send the prompt and handoff to another provider.
- Automatic checks now re-read results under the order lock. A newer failure or in-progress record stops automatic execution. Inspect it before retrying manually.

### Team planning and verification

- Inspect overlapping write scopes before dispatch. The graph explains why a task is waiting. Press **Shift+B** to follow its first unfinished dependency.
- Compare per-role estimates from local history. With summary sharing enabled, direct dependents can receive changed paths and open questions. Open **4 Knowledge** to replay archived Team runs.
- In a trusted supervised project, use **v → Shift+A** during a Team run to inspect the commands and opt into automatic checks for listed write orders. Checks require a matching independent review. Merges still require confirmation.

### 启动与故障恢复

- 在 `lazynoodle welcome` 按 **3** 只读检查环境，按 **4** 初始化或启动。诊断页按 **u** 沿用项目路径，启动失败后按 **d** 检查。向导会在询问是否启动前检查技能和执行者。
- 托管启动会解析项目软链接，版本不兼容时给出具体提示。仍需使用上游 Noodle v0.1.5。
- **F8** 区分静默和卡住，并为限流、额度、认证、连接、服务不可用及上下文超限提供排查建议。符合条件的团队任务失败后，按 **Enter** 或点「改派」预览，另行确认后才会向替代执行者发送任务和交接内容。
- 自动验收取得工单锁后会重新读取结果。发现新的失败或运行中记录时停止自动执行，核对后可手动重试。

### 团队规划与验收

- 派发前查看写入范围重叠的任务。工作流显示等待原因，按 **Shift+B** 定位第一个未完成的上游任务。
- 按角色查看本地历史估算。启用摘要共享后，可向直接下游交接修改路径和未决事项。在 **4 知识库** 回放已归档的团队任务。
- 在可信项目的监督模式下，团队执行期间按 **v → Shift+A** 核对命令，可为列出的写入工单开启自动验收。独立审核通过且提交匹配后才会检查，合并仍需人工确认。

## v2.4.0

### Team operations and recovery

- Open **a** on the workflow graph for live activity, **t** for tool events and alerts, or **e** for the execution timeline. Observed changes use the time the dashboard saw them. Tap the header to switch views on mobile.
- Press **i** to steer a running session or pause Team dispatch. While paused, reassign eligible work before it starts. Steering can restart a session.
- Compare agent outcomes with **F10 → Tab**. Assignment suggestions consider similar tasks, concurrent work and availability. **F7** applies or undoes the suggestion before dispatch.
- For eligible failed Team work, press **F5 → r** to inspect the original prompt and upstream handoff. **F7** selects a replacement using its default model. **Enter** confirms one retry. Switching providers shares the prompt and handoff with the selected provider. Check for repeated side effects and charges.
- Merge failures and review decisions no longer count as execution failures in provider suggestions or trigger retries when identified by scheduler records. The client checks the main checkout again before requesting a merge.

### 团队操作与故障恢复

- 工作流拓扑按 **a** 看实时活动，**t** 看工具事件和告警，**e** 看执行时间线。「观察」表示看板首次看到变化的时间。手机点标题切换视图。
- 按 **i** 向运行中的会话追加指令或暂停 Team 派发。暂停后可改派符合条件的未启动任务。追加指令可能重启会话。
- **F10 → Tab** 对比执行质量。分配建议参考同类任务表现、并行负载和执行者可用性。派发前按 **F7** 采用建议，再按一次撤销。
- 符合条件的 Team 执行任务失败后，按 **F5 → r** 核对原任务和上游交接。**F7** 选择替代执行者的默认模型，**Enter** 确认重试一次。改派会向新服务商发送原任务和交接内容，请先核对重复操作和计费风险。
- 有调度记录可识别的合并失败和人工审核决定不再触发重试，也不会拉低分配建议中的执行成功率。请求合并前重新核验主工作区。

## [v2.3.0](https://github.com/Jet-SI/lazynoodle/releases/tag/v2.3.0)

### Team workflow graph

- Follow parallel tasks side by side. Cards show the agent, status and elapsed time where space permits. Narrow screens and ambiguous crossings use the dependency list.
- Press **↑↓** to follow dependencies, **Shift+←/→** to move between cards on the same level, or **j/k** to step through every task.
- Drag the divider to resize the graph. Scroll over the graph to pan, **Shift+wheel** to pan sideways, or scroll over the preview to read without changing tasks.
- **PgUp/PgDn** now stay on the selected task even for short reports. **Space** expands the original request when available. **+** enlarges the graph or the open report.

### Team 工作流拓扑

- 并行任务横向排列，卡片展示执行者和状态，空间充足时显示耗时。窄屏和容易误读的交叉依赖自动采用列表。
- **↑↓** 沿依赖移动，**Shift+←/→** 切换同层卡片，**j/k** 逐项选择。
- 拖动分隔线调整上下区域。图内用滚轮平移，**Shift+滚轮** 横移。下方正文独立滚动，小窗口也为正文留出空间。
- **PgUp/PgDn** 翻页不会切换任务。**Space** 展开或收起自动附加的原始需求。**+** 放大拓扑或已打开的报告。

## [v2.2.0](https://github.com/Jet-SI/lazynoodle/releases/tag/v2.2.0)

### Agent visibility and resource management

- Follow active workflow paths and see confirmed outcomes. Set `LAZYNOODLE_MOTION=off` to disable animation.
- Inspect OpenFactory v1 needs, quotas and daily token usage. Press **r** to reload files or **w** to watch them every 15 seconds. Failed refreshes retain the last good snapshot.
- Estimate quota exhaustion from local samples. Preview optional Codex and Claude profile selection. Routing requires explicit configuration and separately exported snapshots.
- Try the usage view with the included example files. Existing projects need no configuration changes.

### 工作流与资源管理

- 工作台提示已确认的任务结果，拓扑突出正在执行的路径。设置 `LAZYNOODLE_MOTION=off` 可关闭动画。
- 项目中心读取 OpenFactory v1 待办、额度和每日 Token 用量。按 **r** 重读文件，按 **w** 开关每 15 秒重读。读取失败保留上次成功的数据。
- 样本充足时显示预计用尽时间。可选配 Codex 和 Claude 多账号路由。需另行导出快照，默认不会切换执行账号。
- 发布包附带示例数据，可离线体验用量页。现有项目无需更改配置。

[Usage demo](https://github.com/Jet-SI/lazynoodle/blob/v2.2.0/docs/usage.gif) · [Account routing](https://github.com/Jet-SI/lazynoodle/blob/v2.2.0/docs/account-routing.md)

## [v2.1.0](https://github.com/Jet-SI/lazynoodle/releases/tag/v2.1.0)

### One dashboard, simpler startup

- **Upgrade** — Remove `--v2` from aliases and scripts. The dashboard now opens in Studio by default. Use `lazynoodle up` to start or attach, or `lazynoodle` to connect to a running scheduler. Quitting stops only a scheduler started by that invocation of `up`.
- Try `lazynoodle demo` offline. Follow three simulated agents, press **F8** (**8** on compact screens) to inspect a quiet Codex session, then **Esc**, **5**, **d** to inspect a sample diff. No agent calls or task dispatch.
- Demo and welcome share language and appearance preferences. Command help shows relevant options, and `resume --help` works before opening a project.

### 统一看板，简化启动

- **升级提示** — 请从别名和脚本中删掉 `--v2`。Studio 已成为默认界面。运行 `lazynoodle up` 启动或连接调度器，已有调度器时可直接运行 `lazynoodle`。退出时只会停止本次 `up` 启动的调度器。
- 运行 `lazynoodle demo` 离线体验三个模拟 Agent。按 **F8**（紧凑布局可按 **8**）查看 Codex 静默告警，按 **Esc** 返回后依次按 **5** 和 **d** 查看示例差异。演示不会调用模型或派发任务。
- 演示和欢迎页共用语言与外观偏好。子命令帮助只显示适用的选项，首次使用也能查看 `resume --help`。

## [v2.0.1](https://github.com/Jet-SI/lazynoodle/releases/tag/v2.0.1)

### Agent alerts and safer reviews

- Tasks and Agents surface problems first. Red marks stuck or unhealthy sessions. Orange shows minutes without activity after two minutes. The graph highlights both the stage and its order. Press **F8** or tap the alert count for details.
- On macOS, opt in to desktop notifications with `LAZYNOODLE_NOTIFY=1 lazynoodle up`. Only new incidents after attachment trigger a notification. No task text is included.
- Review actions recheck the local worktree before sending. Rejection and change requests stop if the tree cannot be verified or has unsaved Git changes. Back up ignored files separately and avoid concurrent writes during review.
- Verification skips confirmed superseded attempts. The work pool reports merge decisions, isolates unreadable tickets and rejects duplicate JSON fields on import.
- On compact screens, open the work pool from **n**, tap to read or create a draft, then use separate **Run** and **Send** controls to dispatch.

### Agent 异常提醒与审核保护

- 任务和 Agent 列表优先显示异常。红色表示卡住或健康状态异常，橙色显示两分钟以上的静默时长。拓扑同步标出阶段和所属工单。按 **F8** 或点顶部告警数查看详情。
- macOS 可用 `LAZYNOODLE_NOTIFY=1 lazynoodle up` 开启系统通知。仅提醒连接后新增的异常，通知中不包含任务正文。
- 审核操作发送前重新检查工作树。存在未提交修改或无法核实工作树时，阻止拒绝和要求修改。请单独备份 Git 忽略的文件，审核期间避免并发写入。
- 验收队列跳过已确认被替代的旧稿。工单池显示合并结果，跳过损坏记录并提示，导入时拒绝重复 JSON 字段。
- 窄屏可从 **n** 进入工单池，点选阅读、新建和填写草稿，分两步点“派发”和“确认”执行。

## [v2.0.0](https://github.com/Jet-SI/lazynoodle/releases/tag/v2.0.0)

### Work pool and independent review

- Press **b**, then **n** to save a scoped ticket. Read it before dispatching with **y**. Drafts and previous attempts remain available across sessions.
- Assign different providers for implementation and review. Approval is tied to the actual reviewer, worker session and commit. A request for changes can start a fresh worktree within the attempt, time and reported spend limits.
- Press **v** to verify a temporary merge against the current local integration branch. Conflicts, stale evidence and superseded revisions block approval. Merge remains manual.
- Inspect Open Factory Spec 0.2.0 metadata with `lazynoodle factory inspect factory.yaml`. This read-only command validates a subset of fields.

Managed mode supports Codex and Claude. Verified Jet.8 also supports AGY. Spend limits depend on reported usage and stop new dispatches only. Checks execute local code with your permissions. Run them only in trusted projects. Existing verification evidence must be refreshed.

### 工单池与独立审核

- **b → n** 创建工单，填写范围、验收条件和预算。读完后按 **y** 派发。草稿和返工记录可跨会话保留。
- 执行和审核使用不同工具，审核结论绑定实际审核者、执行会话和提交。要求修改时可在新工作树中限次返工。
- **v** 打开验收队列，在临时目录验证与最新本地集成分支的合并结果。冲突、过期记录和旧稿会被拦截，最终仍由人工确认合并。
- 可只读预览 Open Factory Spec 0.2.0 的部分元数据。

托管模式支持 Codex 和 Claude，已核实的 Jet.8 还支持 AGY。费用阈值依赖已上报用量，只限制后续派发。验收命令使用本机权限，仅在可信项目中运行。升级后旧验收记录需要重新验证。

## [v1.4.1](https://github.com/Jet-SI/lazynoodle/releases/tag/v1.4.1)

- Guard local v0.1.5 worktree changes with a review message before execution. Block new dispatch on unverified external schedulers.
- Initialize manual queues with local skills and provider routing. Check startup readiness and keep Git exclusions local.
- 托管工作树在执行前登记审核消息。未核实审核能力的外部调度器禁止新派发。
- 初始化手动队列、技能和执行者路由。诊断启动条件，使用本地 Git 排除规则。

## [v1.4.0](https://github.com/Jet-SI/lazynoodle/releases/tag/v1.4.0)

- [Project setup](docs/bootstrap.md) with `init` and `up`. Reopen the last connected project with `resume`. Run `check-update` to query GitHub explicitly.
- Search commands with Ctrl+P in both layouts. Drag the divider or use < and >. The dashboard remembers the selected page, tab, row and width.
- Archive or ignore failed sessions locally in F8. Restore them or reopen an available original prompt as a draft.
- [Save team assignments](docs/roster.md), [pause future dispatches or opt in to result summaries](docs/intervention.md). Cleanup retains branches unless explicitly requested.
- [启动向导](docs/bootstrap.md)支持初始化、启动与连接。新增恢复上次项目和手动检查更新。
- 两种布局都支持模糊搜索命令、拖动分隔线和恢复上次视图。F8 支持归档、忽略、恢复及重新起草。
- 新增[团队预设](docs/roster.md)、[暂停后续派发及可选摘要共享](docs/intervention.md)。清理已合并工作树时可显式指定同时清理分支。

## [v1.3.0](https://github.com/Jet-SI/lazynoodle/releases/tag/v1.3.0)

[Multi-project dashboard, plan editing and workflow templates · 多项目看板、计划编辑及模板](docs/v1.3.md)
