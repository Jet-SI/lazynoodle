# Work pool / 工单池

[中文说明](#中文说明)

Use LazyNoodle 2.0 from an initialized project root. Press **b**, then **n**. Enter the goal, paths, acceptance criteria, optional project check names, two different providers, maximum attempts, minutes and reported spend threshold. Use **↑/↓** to change fields and **Ctrl+U** to clear. **Enter** on the last field saves a local draft. No provider runs during creation.

On compact terminals, open the work pool from **n**. Tap a row to read it. Scroll to the end of a draft, then tap **Run** and **Send** in different cells to dispatch. The list warns about unreadable tickets and keeps valid entries visible. Use unique lowercase field names in imports. Duplicate and null fields are rejected.

For multiple criteria or paths containing commas, use a JSON file outside the checkout. Edit the example before importing.

```sh
lazynoodle work example > /tmp/my-ticket.json
```

```sh
lazynoodle work add /tmp/my-ticket.json
lazynoodle work list
lazynoodle work show ID
```

- **b** opens the pool. **r** refreshes. **Enter** or **→** opens details. Read to the end and press **y** to dispatch in supervised mode. Only one team runs per project at a time. The next draft waits for your decision.
- Paths ending in a slash include descendants. Use exact filenames otherwise. The worker receives the contract and check names. Project commands stay in [local verification settings](verification.md). All configured checks remain required. A changed policy blocks the ticket until restored or replaced.
- The reviewer checks the exact commit. A request for changes can trigger a fresh worktree, up to three attempts including the original. Old revisions cannot merge through this client. An uncertain verdict or failed review stops dispatch. The worker and reviewer must use different providers. Managed mode supports Codex and Claude. A verified Jet.8 scheduler also supports AGY. Review approval is bound to the worker session, reviewer identity and commit. Their access to local files depends on their own permissions.
- Time and reported USD thresholds stop **new dispatches**. Running commands continue. Missing cost reports can understate spend. Zero USD disables the threshold. Use provider-side limits for billing control.
- Inspect the diff and press **v** for verification. A passing review and current checks are required before a manual merge. Other clients and direct Git operations can bypass local checks.
- Drafts and revision records live under the user's private LazyNoodle teams directory, keyed by runtime path. They include prompts and reviewer feedback. Keep credentials out of tickets.
- `lazynoodle factory inspect factory.yaml` previews names and repositories from [Open Factory Spec 0.2.0](https://github.com/warpdotdev/open-factory-spec/blob/main/docs/factory.md). It checks a subset of metadata, ignores operational settings, rejects aliases and duplicate keys, and never follows external references or creates tickets.

Before rejecting or requesting changes, save your work outside the worktree. LazyNoodle blocks these actions if it cannot verify the local tree or detects uncommitted changes, including untracked files. Git-ignored files and changes made after the final check are outside this protection.

## 中文说明

窄屏可从 **n** 打开工单池。点选工单阅读，草稿滚动到底后，依次点不同位置的“派发”和“确认”才会执行。列表会提示并跳过无法读取的工单。导入时字段名须为小写，不允许重复或填入 null。

拒绝或要求修改前，请先将重要内容备份到工作树之外。无法核实本地工作树或检测到未提交改动（包括未跟踪文件）时，LazyNoodle 会阻止这两项操作。Git 忽略的文件和最后一次检查之后写入的改动不在保护范围内。

在已初始化项目的 2.0 看板按 **b → n**。依次填写目标、范围、验收条件、项目检查名、执行者、审核者、总轮数、分钟数和已报费用阈值。**↑↓** 切换字段，**Ctrl+U** 清空，最后一项按 **Enter** 只存草稿。多条验收条件或带逗号的文件名可用上面的 JSON 示例导入。

1. 按 **b** 打开工单池，**r** 刷新，**Enter** 或 **→** 阅读。读到底按 **y** 才会在监督模式下派发，可能产生费用。一个项目同时只运行一个团队，下一张草稿需要手动选择。
2. 目录以斜杠结尾，文件名精确匹配。执行者能看到工单和检查名称，命令取自[本机验收配置](verification.md#中文说明)。项目检查全部保留。配置变化后需恢复原配置或重新建单。
3. 审核者必须使用不同的执行工具。托管模式支持 Codex 和 Claude，已核实的 Jet.8 调度器还支持 AGY。审核结论绑定执行会话、审核者身份和提交。审核针对具体提交，明确要求修改时可以在新工作树返工，含首轮最多三轮。旧稿无法通过本客户端合并。审核结果不确定或审核失败时停止派发。
4. 时长和已报费用达到阈值后停止后续派发，已运行的任务继续。费用填 0 表示不限，服务商漏报会导致低估。需要硬性限额时请在服务商侧设置。
5. 按 **d** 检查差异，按 **v** 进入验收队列。独立审核和当前验收均通过后，仍需手动确认合并。限制只作用于当前客户端，直接使用 Git 或其他客户端可以绕过。
6. 草稿、提示词和历轮审核意见按运行目录保存在当前用户的本机状态目录中。请勿填写密钥。
7. 用 `lazynoodle factory inspect factory.yaml` 只读预览名称和仓库。仅检查部分元数据，不接受 YAML 别名和重复键，不解析外部引用、不执行钩子、不创建工单。
