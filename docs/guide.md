# Operator guide · 操作指南

## Preferences · 个性化

Create `~/.config/lazynoodle/tui.toml` or use `$XDG_CONFIG_HOME/lazynoodle/tui.toml`. These settings apply to this client across projects. Enable only providers supported and authorized by your scheduler.

全局配置文件只影响本客户端。按需选用下面的字段，先确认调度器支持对应执行者，且你愿意把任务内容发送给它。

```toml
language = "auto" # zh, en or auto
sidebar_percent = 35

[theme]
focus = "#61E4B7"
accent = "#85C8FF"
selection = "#30374A"

[keys]
new = "N"

[routing]
build = "codex"
ui = "claude"
test = "agy"
review = "claude"
```

Without routing rules, tasks start with your project's default provider. With rules, the new-task dialog recognizes review, test and UI keywords in that order and otherwise uses build. Templates select their own category. F2 cycles through implementation, UI, testing, review and the original text. Check the provider in the title. Tab to Agent and use arrow keys to override the selection before Enter. Manual selection survives template and text changes. F3 returns to automatic routing. Esc keeps one non-empty new-task draft per project in memory. F4 from the board restores it without submitting. Quitting clears all drafts. If submission was not acknowledged, check the queue before sending again. Ctrl+O skips unavailable projects after the first connection.

默认使用项目配置的执行者。启用分配后，按审核、测试、界面、开发的优先级匹配中英文关键词。F2 依次切换实现、交互、测试、审核及原文。按 Tab 到 Agent 字段，用方向键手动选择，Enter 提交，手动选择后，更换模板和编辑正文都不会改变执行者。F3 恢复自动分配。Esc 收起新任务，每个项目在内存中保留一份非空草稿。在看板按 F4 恢复，不会自动提交。退出程序后草稿清除。若提交未确认，重发前先检查队列。首次连接成功后，Ctrl+O 会跳过离线项目。

## Review and recovery · 审核与恢复

- Use **R** to draft a new task from the selected prompt or title. Check the entire draft before sending it. **V** on a pending review drafts a read-only cross-check with another provider. The instruction is a prompt, not an access control. Enforce read-only access in the agent runtime when required.
- A supervised scheduler may only queue work with branch commits. Check **d** before **m**. An exit code alone does not establish that work was delivered. Never grant blanket permissions to a headless CLI. Scope any permission to the intended worktree, files and commands.
- `--retry-once` watches newly acknowledged, single-stage submissions while attached for up to an hour. It requests one requeue if a matching failed order is still visible, inactive, and outside review. A scheduler that drops failed orders immediately may never expose that state. Adding `--fallback agy` sends a fresh copy to AGY with its default model if the original provider differed. This can repeat side effects and incur charges. Use only for idempotent work. Retry is off by default.
- The usage panel summarizes snapshot and event data. Coverage varies across agents and sessions. Check provider billing separately.

按 **R** 从任务描述或标题起草新任务，按 **V** 从待审分支起草交叉审核。发送前检查全文。只读提示不能替代运行时权限隔离。监督模式下应提交到任务分支，按 **d** 核对，再按 **m** 合并。非交互授权限定到目标工作树、文件和命令。

默认不重试。加 `--retry-once` 后，本次连接会在一小时内跟踪新提交且已经确认接收的单阶段任务。只有快照仍可见、已失败、未运行且不在审核中的匹配工单才会尝试重排一次。另加 `--fallback agy` 会把其他执行者的失败任务发给 AGY，使用默认模型。仅用于可安全重复的任务，注意再次计费和跨服务发送的内容。用量页仅汇总已上报数据。

## Live logs and reviews · 实时日志与审核

Press **f** in live logs to freeze the visible log buffer. Press **f** again to jump to the latest output. When a local commit is shown in the review dialog, LazyNoodle checks the branch and commit again before sending your decision. If either changed, reopen the diff. The scheduler still controls the final merge.

在实时日志中按 **f** 暂停，日志轮换时仍可阅读原有内容。再按 **f** 跳到最新输出。审核弹窗显示本地提交号时，发送决定前会再次核对分支和提交。如有变化，请重新查看差异。最终合并由调度器执行。

## Cleanup · 工作树清理

Stop the scheduler first. Run `lazynoodle --clean-merged` for a preview. Add `--apply` to remove eligible worktree directories. Local branches are retained. Only recognized task names under .worktrees on main or master with empty queues, no unique commits, and no local or ignored changes qualify. Git may refuse a locked tree. A rebased branch may still have unique commits.

先停止调度器，运行 `lazynoodle --clean-merged` 预览，再加 `--apply` 才移除工作树目录，分支保留。仅处理 main 或 master 下符合命名规则、队列为空、没有独有提交及本地或忽略文件的任务工作树。变基后的分支可能仍有独有提交。

## Team runs · 团队编排

In a supervised project, open **n**, describe the goal and press **F5**. **F2** cycles development, bug fix and read-only release audit. **Enter** sends the goal to the build provider for planning. Read the proposed tasks, dependencies and providers with **j/k**. A second **Enter** authorizes dispatch, including peer reviews. **X** stops further dispatch only. **Esc** returns to the board and **F5** reopens progress.

- The client accepts one to six assignments. Dependencies may reference earlier tasks only. Check scopes for overlap before dispatch. Workers receive the original request and their assignment. Team mode uses default models and the routing table, defaulting to Codex for planning/build, Claude for UI/review and AGY for tests. The single-task form's model, skill and provider overrides do not apply.
- Independent tasks prefer less busy providers in dispatch order. Noodle enforces concurrency. Pending local commits trigger a different reviewer when the worktree is available. Read the report and diff before manually merging. A completed review means the session ended, not that the change passed. Read-only instructions require runtime enforcement.
- A local worker continues when the board closes or changes projects. Planning pauses for approval. Keep the scheduler running. Dependencies wait for scheduler completion events and any dispatched review. Errors halt dispatch. With `--retry-once --fallback agy`, an unchanged, inactive, visibly failed worker can be sent once to the fallback provider before review. This can repeat side effects. Team costs use positive amounts reported by archived sessions only.

监督模式下按 **n** 输入需求，按 **F5** 打开团队模式。**F2** 切换开发、修复、只读发版检查。首次按 **Enter** 只请求规划，使用 **j/k** 检查分工、依赖和文件范围，再按 **Enter** 允许派发及交叉审核。**Esc** 返回看板，**F5** 查看进度，**X** 停止后续派发，已提交的任务继续运行。

每次规划 1–6 项，仅可依赖前面的任务。各执行者收到原始需求和自己的分工，使用团队路由和各自默认模型，不沿用单任务表单的模型、技能和执行者设置。默认由 Codex 规划和开发、Claude 负责界面和审查、AGY 测试。独立任务优先派给负载较低的已分配执行者，并发上限由 Noodle 控制。

本地待审提交可定位时，自动派给另一位执行者审查。审查结束不代表通过，请看报告和差异后手动合并。只读约束需由运行环境落实。下游等待调度器完成事件和已派发的审查。关闭看板或切换项目后，本地后台进程继续派发。规划完成后等待人工确认，请保持项目调度器运行。异常时停止派发。显式启用 `--retry-once --fallback agy` 后，未进入审核且未被编辑、已停止运行、失败状态仍可见的执行任务可转交一次，注意重复执行风险。费用仅汇总历史会话已上报的正数金额。


## Recovery and graph · 恢复与拓扑

One team per project. The latest team, including prompts, is saved under `~/.local/state/lazynoodle/teams/` with user-only permissions. Reopen the board to recover a stopped worker on the same scheduler. A changed scheduler or unconfirmed send stops the run. Check the queue before resubmitting. **X** stops future dispatch in **F5**. Work already sent continues.

**3** shows approved dependencies, including dispatched reviews. Use up/down to browse, left/right for the first prerequisite or successor. Outside team mode the graph shows scheduler ownership, defaulting to the most recent order when idle. **t** toggles all history. In **5**, use Space to expand groups. **In history** means the same Git tree appeared within the latest 4,096 integration commits. This does not authorize cleanup.

每个项目同时支持一组团队任务。最近一次计划和任务描述仅保存在本机用户私有目录 `~/.local/state/lazynoodle/teams/`。后台进程意外退出后，重开看板可在同一调度器上恢复。若调度器更换或发送未确认，派发会停止，请先查队列。按 **F5** 再按 **X** 停止后续派发，已发出的任务会继续。

**3** 显示已确认的任务依赖和派出的交叉审核。上下选择节点，左右跳到首个前置或后续节点。普通模式显示调度器的任务归属，空闲时默认显示最近一组。按 **t** 切换全部历史，在 **5** 按空格展开分组。“已收录”表示最近 4096 个集成提交中出现过相同完整文件树，不改变清理资格。

## Team review policy · 团队审核策略

For new supervised plans in v0.4, inspect the write paths and added dependencies in **F5**. A directory overlaps all its children, even across letter case. Missing scopes serialize with other writers. An empty list requests read-only work. These are scheduling hints. Use runtime permissions to enforce access.

Before the first Enter in **F5**, **F3** enables revisions for this plan only. This is off by default and unavailable for release audits. Each scoped writer can incur up to two additional work and review pairs. Review feedback goes to the replacement worker. Previous orders remain pending for comparison. LazyNoodle blocks superseded drafts, but other clients may still merge them.

A reviewer returns only JSON, for example `{"head":"<full commit ID>","verdict":"changes","summary":"The empty input test fails."}`. A matching `pass` lets you inspect **d** and confirm **m** manually. A `changes` verdict starts a fresh order only if revisions are enabled, the original is pending and a write scope and revision budget remain. Otherwise dispatch stops. A `risk` verdict, malformed response or stale commit also stops dispatch. After a stop, inspect the diff yourself before overriding a warning. Older saved plans keep their original behavior.

新版监督计划会显示写入路径和自动补充的依赖。目录与子文件重叠时串行执行，比较时忽略大小写。未声明范围的任务与其他写入任务串行，空列表表示只读。调度器按声明安排顺序，实际权限由运行环境控制。

在 **F5** 窗口首次按 Enter 前，用 **F3** 开启本次计划的自动返工。默认关闭，只读发版检查不可用。每项有明确写入范围的任务最多增加两轮执行和审核，可能额外计费。审查意见会发给返工执行者。旧稿保留在待审列表中供对照，LazyNoodle 会拦截旧稿合并，其他客户端仍可能合并它。

审核结果须包含完整提交号、结论和摘要。通过后按 **d** 查看差异，按 **m** 人工确认合并。只有原稿仍待审且满足返工条件时，“需修改”才会另派工单。其余情况、风险、格式错误或提交变化均停止后续派发。停止后如要忽略警告，请先自行核对差异。旧版已保存的计划沿用原有行为。

## Project overview and revision graph · 项目总览与返工链

```sh
lazynoodle --project-dir ~/src/a --project-dir ~/src/b
```

Start on a running project. **F6** lists only the roots passed at launch. It reads local scheduler snapshots while open, with up to four concurrent probes and a five-second pause between batches. Select with **j/k**, press **Enter** to switch or **Esc** to stay. **r** refreshes when idle. Offline projects cannot be selected for switching. **Ctrl+O** still cycles projects. The overview never starts a scheduler.

In **3**, follow each team's original work, review, revision and re-review. Select a node to see its commit and review summary when available. Press Enter to read the original report. Downstream links follow the latest round.

第一个项目需已启动调度器。**F6** 只列出启动时指定的项目。打开浮窗期间每批最多并发查询四个本机调度器，查询结束五秒后刷新。**j/k** 选择，**Enter** 切换，**Esc** 返回，空闲时按 **r** 刷新。离线项目无法切入，浮窗不会启动调度器。**Ctrl+O** 仍可轮换项目。

按 **3** 查看团队拓扑，逐轮跟踪原稿、审核、返工与复审。选择节点查看已有的提交号和审核摘要，按 Enter 阅读原报告。下游依赖指向最新轮次。

## Provider checks and team spend · 执行者预检与费用

The new-task dialog and F5 inspect the client's PATH and recent reports in this project. A missing local CLI or a recent write denial for a writing task triggers a warning. The scheduler may have another PATH. This check neither runs the CLI nor verifies credentials or grants permissions. Among eligible alternatives, fewer active sessions take priority.

**F7** changes the proposed provider and resets its model in a new single task. In F5 it can change the planner before planning or apply **all** suggestions in the assignment preview, including changes needed for independent review. Inspect the resulting assignments before **Enter**. Ignoring the advisory keeps your selection.

**F4 inside F5** cycles off, $1, $5, $10 and $25 before planning or dispatch. A team reaching the threshold stops before the next dispatch, including reviews and revisions. It does not cancel running work. Only positive costs from archived team sessions count, including planning. Unknown costs and work in flight can exceed the threshold. This is a local dispatch rule, not a billing cap. The board's normal F4 shortcut still restores drafts.

新建任务和 F5 团队窗口会检查当前终端的 PATH 和本项目近期报告。找不到执行者命令，或写入任务对应的执行者近期被拒绝写入时，会显示提醒。调度器可能有不同的 PATH。预检不会调用模型、验证登录或调整权限。候选执行者中优先推荐当前运行任务较少的。

单任务按 **F7** 采用建议，模型恢复到对应默认值。团队模式请求规划前可以替换规划者，在分工预览时按 **F7** 会采用全部建议，包括为保持独立审核而调整审核者。检查后再按 **Enter** 派发。忽略提示会保留原选择。

**F5 内按 F4** 在关闭、1、5、10 和 25 美元之间切换。请求规划前或确认分工前均可设置。达到阈值时停止下一次派发，包括审核和返工，已运行的任务继续。仅累计本次团队已归档会话的正数费用，包括规划费用。未上报和在途费用可能导致实际账单超额。普通看板上的 F4 仍用于恢复草稿。
