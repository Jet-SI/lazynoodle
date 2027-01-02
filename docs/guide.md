# Operator guide · 操作指南

[v1.3 controls · 编排、项目中心和开发者工具](v1.3.md)

## Reading and navigation · 阅读与导航

**→ or Enter** reads the selected item, including pending reviews, worktrees and history summaries. **← or Esc** returns. Use **d** for diffs and **Space** to fold or expand groups. Use **j/k** to move by row or **Shift+←/→** to follow siblings and dependencies in the graph. Forms and confirmation dialogs keep their own Enter actions.

**→ 或 Enter** 都能阅读选中项，包括待审报告、工作树详情和历史分组摘要。**← 或 Esc** 返回。按 **d** 查看差异，按**空格**展开或折叠分组。按 **j/k** 逐行选择，在拓扑里按 **Shift+←/→** 切换同层节点或沿依赖关系移动。表单和确认弹窗里的 Enter 仍按提示执行。

## Node actions · 节点操作

Open **2 → i** on the live graph. Select the agent stage, not the order heading, to send a message. The offline demo never sends controls.

- **s** sends text to the selected active session only. The target is checked again before sending. Mentions such as `@schedule` are plain text. The scheduler may interrupt or restart the worker. Acknowledgement confirms receipt only.
- **p** pauses or resumes dispatch for the whole Team. Running tasks and work already handed to the scheduler continue. Resuming may start paid work.
- **r** appears on eligible unsent tasks in a paused Team when another worker is available. Use **←/→** to choose. Reassignment preserves the reviewer and resets the model to default. Resume separately. Tickets, custom workflows and rework rounds are excluded.

在已连接调度器的工作流中按 **i** 打开节点操作，按 **Enter** 确认或 **Esc** 取消。离线演示不会发出控制指令。

- 选中具体的 Agent 节点，按 **s** 追加指令。发送前重新核对会话，正文中的 `@schedule` 按普通文本处理。调度器可能中断或重启该会话。收到回执只表示调度器已接收。
- **p** 暂停或恢复整个 Team 的后续派发。已派发和运行中的任务继续执行。恢复后可能启动新的付费任务。
- 暂停后选中尚未派发的任务，有符合条件的替代执行者时按 **r**，再用 **←/→** 选择。改派后保留审核人，模型恢复默认，需另行恢复派发。工单池任务、自定义工作流和返工轮次不支持改派。

## Agent quality · 执行质量

**F10 → Tab** compares archived sessions in the current project. Press **r** to switch between the last 20 per agent and all available history. The sample excludes active sessions and pending reviews. Success divides successful executions by successes, failures and reported write blocks combined. Manual rework divides explicit change requests by merges, rejections and change requests combined. Automated reviews, retries and merge errors alone do not indicate rework. Time and token figures use positive reports only. Counts in parentheses show coverage. Different task mixes and incomplete reporting limit comparisons. These figures do not change routing.

**F10 → Tab** 查看当前项目的归档会话，按 **r** 切换每人最近 20 次和全部历史。运行中和待审会话不纳入样本。成功率的分母为成功、失败和报告显示写入受阻的执行次数之和。人工返工率的分母为已合并、拒绝和明确要求修改的次数之和。自动复核、重试和合并受阻本身不算人工返工。耗时和 Token 仅采纳正数上报，括号中标出覆盖次数。各执行者的任务类型和上报完整度可能不同，统计结果不改变自动分配。

## Merge checks · 合并前检查

LazyNoodle checks the main checkout when reviews are pending and checks again before sending a merge. Staged or unstaged changes to tracked files, or a failed Git check, block submission and leave the review pending. Untracked files alone do not trigger this check. The scheduler still performs the final merge.

有待审任务时，LazyNoodle 会检查主工作区，并在发送合并请求前复查。已跟踪文件有改动（包括已暂存的改动）或无法核验 Git 状态时，任务保留待审。仅有未跟踪文件不会触发这项检查。最终合并仍由调度器执行。


## Narrow terminals and workspaces · 手机布局与工作区

At 28–67 columns with at least 10 rows, or 68–96 columns with 10–20 rows, the standard workflow tree stacks above a report preview. From the scheduler, Enter opens the failed node shown in the preview. Press 8 for alerts. The bottom bar supports taps when the terminal forwards mouse clicks. Below 28 columns or 10 rows, input pauses until the terminal grows. Hide the keyboard or reduce the font size to resume.

在 28–67 列且至少 10 行，或 68–96 列且 10–20 行的终端中，普通工作流树和报告预览上下排列。选中调度器时，回车可打开预览中的失败报告。按 8 查看告警。终端转发鼠标点击时，可点底栏选择节点、阅读或返回、新建任务。少于 28 列或 10 行时暂停输入，收起软键盘或缩小字号即可恢复。

In alerts, tap Past → Read to inspect a recorded failure. Use the arrows or scroll wheel to navigate. Check opens a takeover preview when a replacement is available. Only pressing Enter in the confirmation screen dispatches the task.

告警底栏点「历史」再点「报告」可查看历史失败记录。用上下箭头或滚轮浏览。有可用的替代执行者时，点「预览」可检查原任务和目标执行者。只有在确认页按 Enter 才会派发。

On narrow terminals, tap a task field and use ‹ › to cycle values. Team opens the plan request for the current goal. The team footer changes by phase. Press 6 from the board to reopen an existing team. Enter requests a plan, applies local assignment edits, or confirms dispatch according to the title. No footer tap dispatches a task.

窄屏新建任务时，可点选字段并用 ‹ › 切换选项。填好目标后点「团队」预览规划请求。团队底栏随阶段切换，在看板按 6 可重新打开已有团队。按标题提示使用 Enter 请求规划、应用分工修改或确认派发。点按底栏不会派发任务。

Use keys 1–5 for Board, Workflow, Lab, Knowledge and Review. Ctrl+P opens commands. Use n for single tasks, team plans or read-only audit plans. Lab shows recorded durations and reported usage. Knowledge includes archived reports and up to 64 KiB per project document at startup (AGENTS.md, README.md, wiki/index.md, docs/README.md).

按 1–5 切换工作台、工作流、实验室、知识库和审核。Ctrl+P 打开命令菜单，n 可选择单任务、团队规划或只读审计规划。实验室显示历史耗时和已上报用量。知识库展示归档报告和启动时读取的上述项目文档，每份最多 64 KiB。

## Preferences · 个性化

Run `lazynoodle settings` offline or press **F9** on the dashboard (**9** on narrow screens). **Ctrl+P** also lists Settings. Move with ↑↓ and change with ←→. Select an agent before entering a model ID. Changing the agent clears the model field. Press Enter to accept the ID, **s** to save for the next launch, or Esc to cancel editing or close the panel. Use a model supported by your provider.

The panel manages `defaults.toml` alongside `tui.toml`. It leaves hand-written preferences and project files untouched. Language priority is `--lang`, `LAZYNOODLE_LANG`, panel, then `tui.toml` and locale. Choose Inherit to defer to the file or Auto for locale. Project routing takes precedence. The fallback agent applies when the project specifies neither agent nor model. A saved model fills a missing model only for the matching agent. Task routes and manual selection still apply.

离线运行 `lazynoodle settings`，或在看板按 **F9**（窄屏按 **9**）。也可按 **Ctrl+P** 选择偏好设置。用 ↑↓ 移动、←→ 切换。先选 Agent，再输入它支持的模型 ID，切换 Agent 会清空模型。Enter 确认模型，**s** 保存，下次启动生效。Esc 取消编辑或关闭面板。

面板只写入与 `tui.toml` 同目录的 `defaults.toml`，保留手写配置和项目文件。语言依次优先使用 `--lang`、`LAZYNOODLE_LANG`、面板、`tui.toml` 和系统语言。选「继承」沿用手写配置，选 auto 跟随系统。只有项目未指定执行者和模型时才使用备用 Agent。项目缺少模型且 Agent 匹配时才补入保存的模型。任务路由和手动选择仍然有效。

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

Stop the scheduler first. Run `lazynoodle --clean-merged` for a preview. Add `--apply` to remove eligible worktree directories. To also remove matching merged branches, preview with `--clean-merged --branches` and add `--apply` only after review. Branches are retained by default. Only recognized task names under .worktrees on main or master with empty queues, no unique commits, and no local or ignored changes qualify. Git may refuse a locked tree. A rebased branch may still have unique commits.

先停止调度器，运行 `lazynoodle --clean-merged` 预览，再加 `--apply` 才移除工作树目录，默认保留分支。若要一并删除对应的已合并分支，用 `--clean-merged --branches` 预览，核对后加 `--apply`。仅处理 main 或 master 下符合命名规则、队列为空、没有独有提交及本地或忽略文件的任务工作树。变基后的分支可能仍有独有提交。

## Team runs · 团队编排

In a supervised project, open **n**, describe the goal and press **F5**. **F2** cycles development, bug fix, read-only release audit, test first, refactor and personal workflows. **Enter** sends the goal to the build provider for planning. Read the proposed tasks, dependencies and providers with **j/k**. A second **Enter** authorizes dispatch, including peer reviews. **X** stops further dispatch only. **Esc** returns to the board and **F5** reopens progress.

- The client accepts one to six assignments. Dependencies may reference earlier tasks only. Check scopes for overlap before dispatch. Workers receive the original request and their assignment. Team mode starts with provider defaults and the routing table, defaulting to Codex for planning/build, Claude for UI/review and AGY for tests. The single-task form's model, skill and provider overrides do not apply.
- Independent tasks prefer less busy providers in dispatch order. Noodle enforces concurrency. Pending local commits trigger a different reviewer when the worktree is available. Read the report and diff before manually merging. A completed review means the session ended, not that the change passed. Read-only instructions require runtime enforcement.
- A local worker continues when the board closes or changes projects. Planning pauses for approval. Keep the scheduler running. Dependencies wait for scheduler completion events and any dispatched review. Errors halt dispatch. With `--retry-once --fallback agy`, an unchanged, inactive, visibly failed worker can be sent once to the fallback provider before review. This can repeat side effects. Team costs use positive amounts reported by archived sessions only.

监督模式下按 **n** 输入需求，按 **F5** 打开团队模式。**F2** 切换开发、修复、只读发版检查、测试先行、重构和个人模板。首次按 **Enter** 只请求规划，使用 **j/k** 检查分工、依赖和文件范围，再按 **Enter** 允许派发及交叉审核。**Esc** 返回看板，**F5** 查看进度，**X** 停止后续派发，已提交的任务继续运行。

每次规划 1–6 项，仅可依赖前面的任务。各执行者收到原始需求和自己的分工，初始使用团队路由和各自默认模型，不沿用单任务表单的模型、技能和执行者设置。默认由 Codex 规划和开发、Claude 负责界面和审查、AGY 测试。独立任务优先派给负载较低的已分配执行者，并发上限由 Noodle 控制。

本地待审提交可定位时，自动派给另一位执行者审查。审查结束不代表通过，请看报告和差异后手动合并。只读约束需由运行环境落实。下游等待调度器完成事件和已派发的审查。关闭看板或切换项目后，本地后台进程继续派发。规划完成后等待人工确认，请保持项目调度器运行。异常时停止派发。显式启用 `--retry-once --fallback agy` 后，未进入审核且未被编辑、已停止运行、失败状态仍可见的执行任务可转交一次，注意重复执行风险。费用仅汇总历史会话已上报的正数金额。


### Reading the Team graph · 读懂团队拓扑

The plan node counts completed assignments. `ctx` shows reported context window usage, while `tok` shows reported tokens. Missing readings stay blank. A **!** marks a dependency added to serialize writes. Select the node to inspect the source step and scope. Shared lines that also carry manual dependencies keep their normal color.

规划节点显示已完成的任务数。`ctx` 表示上下文窗口占用，`tok` 表示上报的 Token 数，缺失时留空。**!** 表示系统为避免写入冲突而添加了依赖。选中节点可查看来源步骤和写入范围。与手动依赖共用的连线保留原色。

### Blockers and replay · 阻塞定位与回放

In **2 Workflow**, select a waiting Team node and press **Shift+B** to follow its first unfinished dependency, including an active review. Press again to trace a longer chain. A paused run or a full scheduler has no dependency shortcut.

In **4 Knowledge**, open **Replay** for a Team with archived plan and worker sessions. Entries are ordered by start time. Review verdicts require a matching commit. Recorded merge and rejection decisions appear separately. The original reports remain available. Replay reads local history and never reruns a task.

在 **2 工作流** 选中等待依赖的团队节点，按 **Shift+B** 跳到第一个未完成的上游任务或审核。可以连续按键沿依赖向上追踪。暂停或并发已满时不跳转。

在 **4 知识库** 中，已归档规划和执行会话的团队会显示「回放」。按会话开始时间排列，提交号匹配才显示审查结论，合并与拒绝记录单独列出。原始报告仍可查看。回放只读本地历史，不会重新执行任务。

### Estimates and verification · 预估与验收

Team planning shows historical medians before submission and per assignment before dispatch. It looks at up to 20 recent completed sessions in this project for the same provider and role. Roles can be inferred from task titles. Explicit worker model overrides require matching model metadata. Each time, token or USD figure needs three positive reports. Parentheses show coverage. These estimates never affect spending controls. For optional automatic checks during execution see [verification](verification.md).

在请求规划前查看规划预估，派发前查看各任务的执行和审核预估。取当前项目同一执行者、同一任务类型最近最多 20 条已完成会话，类型可能从标题推断。手选模型时只匹配同一模型。耗时、Token 和美元费用分别取中位数，括号内为上报数与样本数，每项不足 3 条正值不估算。预估不影响费用阈值。执行期间可按需开启[自动验收](verification.md)。

### Planning and capacity · 规划与并发

- For a small edit in the default development workflow, **s** (Solo) returns to a single-task draft when offered. It skips Team planning and peer review. Check the route before submitting. Stay in Team to request the smallest independently testable plan.
- Preview shows which earlier task must finish and the overlapping write paths. Unknown write scopes are handled conservatively. Explicit dependencies are listed separately.
- When Noodle reports a positive limit, Team counts active sessions across the project and its own outstanding submissions. Pending human reviews release capacity. Peer reviews take priority. Among ready jobs, Team prefers locally available providers and lower load without changing approved routes. Noodle makes the final scheduling decision.

默认开发流程遇到小改动时，出现「单项」提示可按 **s** 返回单任务草稿，跳过团队规划与交叉审核。核对路由后再提交。继续团队模式时，规划器会尽量按可独立验收的成果拆分。

预览会列出自动串行所依赖的任务编号和冲突路径，写入范围未知时保守处理。显式依赖单独显示。

Noodle 提供正数并发上限时，团队统计项目运行中的会话及本团队已派发但尚未显示的任务。等待人工合并不占并发。优先派发交叉审核，同类就绪任务优先选择本机可用且负载较低的执行者，保留已确认的路由。最终调度由 Noodle 决定。

## Recovery and graph · 恢复与拓扑

One team per project. The latest team, including prompts, is saved under `~/.local/state/lazynoodle/teams/` with user-only permissions. Reopen the board to recover a stopped worker on the same scheduler. A changed scheduler or unconfirmed send stops the run. Check the queue before resubmitting. **X** stops future dispatch in **F5**. Work already sent continues.

**2** shows approved dependencies, including dispatched reviews. Use up/down to browse, left/right for the first prerequisite or successor. Outside team mode the graph shows scheduler ownership, defaulting to the most recent order when idle. **t** toggles all history. In **3**, use Space to expand groups. **In history** means the same Git tree appeared within the latest 4,096 integration commits. This does not authorize cleanup.

每个项目同时支持一组团队任务。最近一次计划和任务描述仅保存在本机用户私有目录 `~/.local/state/lazynoodle/teams/`。后台进程意外退出后，重开看板可在同一调度器上恢复。若调度器更换或发送未确认，派发会停止，请先查队列。按 **F5** 再按 **X** 停止后续派发，已发出的任务会继续。

**2** 显示已确认的任务依赖和派出的交叉审核。上下选择节点，左右跳到首个前置或后续节点。普通模式显示调度器的任务归属，空闲时默认显示最近一组。按 **t** 切换全部历史，在 **3** 按空格展开分组。“已收录”表示最近 4096 个集成提交中出现过相同完整文件树，不改变清理资格。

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

In **2**, follow each team's original work, review, revision and re-review. Select a node to see its commit and review summary when available. Press Enter to read the original report. Downstream links follow the latest round.

第一个项目需已启动调度器。**F6** 只列出启动时指定的项目。打开浮窗期间每批最多并发查询四个本机调度器，查询结束五秒后刷新。**j/k** 选择，**Enter** 切换，**Esc** 返回，空闲时按 **r** 刷新。离线项目无法切入，浮窗不会启动调度器。**Ctrl+O** 仍可轮换项目。

按 **2** 查看团队拓扑，逐轮跟踪原稿、审核、返工与复审。选择节点查看已有的提交号和审核摘要，按 Enter 阅读原报告。下游依赖指向最新轮次。

## Execution timeline · 执行时间线

Press **a** on the workflow graph, then **e** for execution history or **t** for tool events and alerts. Tap the header to cycle through the three views. Scroll with arrows or the wheel. The latest entries appear first, grouped by local date.

The board uses session creation times and matching scheduler stage results for up to 64 recent archived sessions. Elapsed time runs to the stage result and can include review. **Seen** marks first observations during this dashboard session, including waits, retries and worker changes. Up to 64 changes stay in memory. A missing session does not imply success.

在工作流拓扑按 **a**，再按 **e** 查看执行记录，或按 **t** 查看工具事件和告警。手机点顶部标题轮换三个视图。方向键或滚轮翻阅，按本地日期分组，最新记录在前。

看板读取会话创建时间和匹配的调度器阶段结果，最多展示最近 64 条归档会话。耗时截至阶段结果，可能包含审核时间。「观察」表示本次打开看板后首次看到的状态，包括等待、重试和换人。最多保留 64 条内存记录。任务消失不会被判为成功。

## Recover failed Team work · 团队故障恢复

In **F5**, press **r** after an eligible execution failure. Check the failure category against the logs, inspect the original prompt and check the old worktree. **Enter** retries once with the same worker and model. When offered, **F7** selects a different worker with its default model. Press **F7** again to undo, or **Esc** to cancel. On mobile tap **Swap** or **Undo**. Only **Enter** confirms.

Switching sends the original task and upstream handoff to another provider. Completed steps and the independent reviewer stay in place. A retry starts a new order. It does not copy the failed session or its uncommitted files. Side effects and charges may repeat. The background worker rechecks the failed order, budget and eligibility before dispatch.

在 **F5** 中，符合重试条件的执行任务失败后，按 **r** 查看原指令。先对照日志核实故障分类，并检查旧工作树。默认按 **Enter** 由原执行者和模型重试一次。有替代建议时，按 **F7** 选择新执行者的默认模型，再按一次撤销。手机可点「改派」或「撤销」。**Esc** 取消，只有 **Enter** 确认派发。

改派会把原任务和上游交接内容发送给另一家服务商。已完成步骤和独立审核者保留。重试创建新工单，不复制失败会话或未提交文件，可能重复操作或计费。后台派发前会重新检查失败工单、预算和改派条件。

## Provider checks and team spend · 执行者预检与费用

The new-task dialog and F5 inspect the client's PATH and recent reports in this project. A missing local CLI or a recent write denial for a writing task triggers a warning. The scheduler may have another PATH. This check neither runs the CLI nor verifies credentials or grants permissions. Among eligible alternatives, fewer active sessions take priority.

For new tasks and Team previews, suggestions compare active workloads and up to 20 recent sessions of the same type per agent. With equal workloads and no warning, a switch requires at least five known outcomes on each side and a success rate advantage of at least 20 percentage points. Team counts proposed parallel work within each dependency wave. On narrow touch screens, tap the single-task F7 suggestion to apply it.

**F7** changes the proposed provider and resets its model in a new single task. In F5 it can change the planner before planning or apply **all** suggestions in the assignment preview, including changes needed for independent review. Inspect the resulting assignments before **Enter**. Ignoring the advisory keeps your selection. Press **F7** again before dispatch to undo the last suggestion, including model and reviewer changes. On mobile tap **Undo**. This one-step undo stays in memory only. Manual provider or model changes and confirming a team edit clear it. Restoring Auto uses the current prompt.

**F4 inside F5** cycles off, $1, $5, $10 and $25 before planning or dispatch. A team reaching the threshold stops before the next dispatch, including reviews and revisions. It does not cancel running work. Only positive costs from archived team sessions count, including planning. Unknown costs and work in flight can exceed the threshold. This is a local dispatch rule, not a billing cap. The board's normal F4 shortcut still restores drafts.

新建任务和 F5 团队窗口会检查当前终端的 PATH 和本项目近期报告。找不到执行者命令，或写入任务对应的执行者近期被拒绝写入时，会显示提醒。调度器可能有不同的 PATH。预检不会调用模型、验证登录或调整权限。候选执行者中优先推荐当前运行任务较少的。

新建任务和 Team 分工预览会比较当前负载，以及每位执行者最近最多 20 条同类会话。负载相同且没有预警时，双方各有至少 5 个已知结果、成功率相差至少 20 个百分点，才建议换人。Team 预览会把同一批可并行的任务计入预计负载。手机窄屏可轻点单任务顶部的 F7 建议。

单任务按 **F7** 采用建议，模型恢复到对应默认值。团队模式请求规划前可以替换规划者，在分工预览时按 **F7** 会采用全部建议，包括为保持独立审核而调整审核者。检查后再按 **Enter** 派发。忽略提示会保留原选择。派发前再按一次 **F7** 或在手机上点「撤销」，可恢复原分工、审核者和模型。仅在内存中保留一步撤销，手动更换执行者、模型或确认团队编辑后清除。恢复自动分配时按当前描述重新选人。

**F5 内按 F4** 在关闭、1、5、10 和 25 美元之间切换。请求规划前或确认分工前均可设置。达到阈值时停止下一次派发，包括审核和返工，已运行的任务继续。仅累计本次团队已归档会话的正数费用，包括规划费用。未上报和在途费用可能导致实际账单超额。普通看板上的 F4 仍用于恢复草稿。

## Plan editor and monitoring · 分工编辑与监控

In **F5**, cycle templates with **F2** before requesting a plan. To extend the built-ins, add a section to your personal LazyNoodle TOML file. Up to 16 entries are sorted by name. The selected text goes to the planner. Keep credentials out of it. A custom template guides planning only and does not inherit the built-in release audit's read-only rules.

在 **F5** 请求规划前按 **F2** 切换模板。个人配置文件可添加下列段落，最多 16 项，按名称排序。选中的说明会发送给规划者，请勿填写密钥。自定义模板只提供规划提示，不会自动继承内置发版检查的只读规则。

```toml
[workflows]
"Compatibility" = "Capture existing behavior, change only the requested API, then verify backward compatibility."
"性能回归" = "记录基线，在指定范围内优化，最后使用相同输入复测。"
```

In the plan preview, press **e**. Use **j/k** to select a step, **←/→** for the worker, **r** for the reviewer and **1–6** to toggle an earlier prerequisite. A worker cannot review its own delivery. Picking the current reviewer as worker swaps the pair. Overlapping writes still require serialization. **Esc** discards the edit. **Enter** applies it locally. Inspect the preview and press **Enter** again to dispatch. Unconfirmed edits do not survive a restart.

Press **m** on a step to type or paste its worker model ID. **Ctrl+U** clears it to `default`. **Tab** returns to assignment controls so you can edit another step. **Esc** discards the entire draft. **Enter** applies it to preview only. Check each model before confirming dispatch. The planner cannot set models. Planning and reviews always use `default`. Confirmed choices survive worker restarts and same-worker revisions. Changing the worker manually, via **F7** or on fallback resets that step to `default`.

预览分工时按 **e**。用 **j/k** 选任务，**←/→** 换执行者，**r** 换审核者，数字 **1–6** 切换前置任务。选中原审核者执行时两人互换。依赖只能指向更早的任务，写入重叠时保留串行约束。**Esc** 放弃编辑，**Enter** 应用到本地预览，复核后再次按 **Enter** 才派发。未确认的编辑在重启后丢失。

选中节点按 **m** 输入或粘贴执行模型 ID，**Ctrl+U** 清空后使用 `default`。按 **Tab** 返回分工编辑，可继续修改其他节点。**Esc** 放弃整份草稿，**Enter** 仅应用到预览，逐项核对模型后再确认派发。规划器不能指定模型，规划和审核始终使用 `default`。确认后的模型会在后台恢复和同一执行者返工时沿用。手动、**F7** 或失败转交更换执行者时，该节点恢复为 `default`。

The Tasks and Agents lists put alerts first. Red marks a stuck session or red health. Orange shows whole minutes without activity, starting at two minutes. A quiet agent may still be working. The workflow graph also highlights the affected stage and its parent order. Tap the **F8 !** count in the two-line header to inspect alerts.

On macOS, start with `LAZYNOODLE_NOTIFY=1 lazynoodle up` to request desktop notifications while attached. The first snapshot is silent. Each refresh groups new incidents into one count without task text. An escalation from idle to red or stuck triggers a new alert. Unchanged alerts stay silent. In the workflow graph, press **a**, then **t** to see timestamped events from active sessions alongside the last 64 alert observations and changes. This in-memory view resets on exit. A session leaving the active list does not imply recovery. Delivery depends on macOS notification settings.

任务和 Agent 列表会把异常置顶。红色表示调度器标记卡住或健康状态为红色。连续两分钟没有活动记录时，橙色显示静默分钟数，任务仍可能正常运行。拓扑会同时标记阶段和上级工单。双行顶栏可点 **F8 !** 数字查看详情。

macOS 下用 `LAZYNOODLE_NOTIFY=1 lazynoodle up` 启用本次看板的系统通知。首次加载不通知，后续每次刷新只汇总新增异常数量，不发送任务正文。静默升级为红色或卡住会再次通知，同级异常不会重复通知。工作流拓扑按 **a**，再按 **t**，可查看活跃会话带时间的事件和最近 64 条告警观察及变更记录。记录只在内存中保留，退出后清空。会话从活跃列表消失不会被算作恢复。能否显示取决于系统通知设置。

**F8** reports red health, stuck status or at least two minutes without reported activity. It never interrupts a running process. In supervised mode, a failed single-stage execute order with a matching failure event can be handed off manually while visible in the queue. Team orders, pending reviews, rejected deliveries, named skills and prior retries are excluded. Manual takeover is disabled with automatic retry. **Enter** opens the original prompt, **Tab** changes provider and **Enter** requests a fresh order with the default model. Check the old worktree before resending. The provider receives the prompt and may repeat side effects or charges. The original failed order is retained.

**F8** 提示健康状态为红色、调度器标记卡住或至少两分钟没有活动记录的会话，不会自动结束进程。监督模式下，仍在队列且有失败事件的单阶段执行任务可以手动接管。团队工单、待审核、已拒绝、指定技能或已重试的任务除外。开启自动重试时不提供手动接管。按 **Enter** 查看原始任务，**Tab** 换执行者，再按 **Enter** 用默认模型新建工单。原始失败工单保留。提交前检查旧工作树，原始任务会发送给新执行者，可能重复修改或计费。

**Team recovery** · When **F8** shows a suggested replacement for the current failed Team step, press **Enter** or tap **Switch** to preview it. **Esc** cancels. Confirm with **Enter** only after checking the prompt, upstream handoff and possible repeated charges. The dashboard rechecks eligibility before dispatch. Diagnostic hints use reported errors and can be incomplete.

**团队恢复** · 如果 **F8** 为当前团队失败步骤列出替代执行者，按 **Enter** 或点「改派」打开预览。按 **Esc** 取消。核对将发送的任务、上游交接和重复计费风险后，再按 **Enter** 确认。派发前会重新检查条件。诊断建议依据已上报的错误，信息可能不完整。

## Diagnostics and usage · 诊断与用量

Run `lazynoodle doctor --project-dir . --lang en`. Critical local failures return a nonzero exit code. Optional CLIs and an offline scheduler produce warnings. This reads local state and queries the verified local scheduler without running project scripts or checking provider credentials.

Press `1` to inspect up to 20 recent distinct sessions per agent. The score is successes divided by successes, failures and likely write blocks. Rejections and unknown outcomes are excluded. Explicit denials in reports are hints and can be misclassified. With at least five known outcomes, a rate below 50% prompts a write-task advisory. Load takes priority over score for replacement suggestions. No automatic reassignment occurs.

Usage counts each session ID once. Coverage shows how many sessions reported positive cost or token totals. Prices are never inferred. Only the last 256 KiB of raw events are inspected per report. Partial per-turn sums are discarded when truncated.

在项目目录运行 `lazynoodle doctor --lang zh`。关键本地检查失败时退出码非零。可选执行者缺失、调度器离线只提示警告。诊断读取本地状态并查询已核实的本地调度器，不执行项目脚本，也不验证模型账号。

按 `1` 查看每位执行者最近最多 20 次不同会话。成功率为成功数除以成功、失败和疑似写入受阻的总数。拒绝合并和未知结论不计入分母。写入受阻根据报告中的明确拒绝提示判断，可能误判。已知结果至少 5 次且成功率低于 50% 时会提示写入任务风险。推荐替代执行者时优先考虑负载，不自动换人。

用量按会话 ID 去重，覆盖率表示上报正数金额或 Token 的会话占比，不推算价格。每份原始报告只读末尾 256 KiB，截断时不累加残缺的逐轮数据。

## Past issues · 历史问题

In **F8**, press **h** to inspect up to 20 recent failures or likely write blocks separately from live alerts. Reports can mention a denial without actually being blocked. Use **Enter** to read the report, **j/k** to scroll, **g/G** for the top or bottom, and **Esc** to go back. When another eligible provider is shown, **n** opens an empty task with that provider selected. Review prior changes and enter fresh instructions. No report, prompt or worktree is transferred. Submitting a new task may incur costs.

在 **F8** 中按 **h** 查看最近最多 20 条失败或疑似写入受阻记录。它们不计入实时告警。报告提到权限被拒也可能误判。按 **Enter** 阅读报告，**j/k** 滚动，**g/G** 跳到首尾，**Esc** 返回。底部显示替代执行者时，按 **n** 可打开预选该执行者的空白任务。先检查旧工作树，再输入新指令。不会复制旧报告、原提示词或工作树，提交新任务可能产生费用。
