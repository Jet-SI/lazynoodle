# Practical workflows · 使用案例

## Review a failing task · 整理失败任务

In **F8**, inspect the reported reason and check the old worktree. **a** archives the failure and **i** marks it ignored. Both hide the session from current work without changing Noodle. Press **h** for history and **r** to restore. **d** opens an editable draft only when the original stage can be identified. Check the provider and any prior side effects before submitting. A new run can incur charges.

在 **F8** 查看失败原因，核对旧工作树。按 **a** 归档或 **i** 忽略，两者都只在本机隐藏当前失败记录。按 **h** 查看历史，按 **r** 恢复。原始阶段可核实时，按 **d** 可重新起草。提交前检查执行者和上次任务产生的改动，重新执行可能重复计费。

## Split a change across agents · 拆分开发任务

Start with a trusted disposable project. Open **n**, choose a team plan in Studio or press **F5** in the single-task editor. Ask for independent parser and UI changes followed by a regression test that depends on both. Planning can incur charges. Review the files and dependencies, then press **e** to adjust assignments. Save slot **A** and reuse it later with **a**. Review again before dispatch. **P** pauses further dispatch while existing jobs continue.

在可信的临时仓库按 **n**，在五工作区里选择团队规划，或在单任务编辑器按 **F5**。可要求并行修改解析器和界面，两项完成后再跑回归测试。请求规划可能产生费用。检查文件和依赖，按 **e** 调整分工。按 **A** 保存，下次按 **a** 载入。确认预览后才派发。按 **P** 暂停后续派发，已收到任务的执行者继续运行。

[Team rosters · 团队预设](roster.md) · [Summary sharing · 摘要共享](intervention.md)

## Return to work · 恢复工作

Use `lazynoodle resume` for the last project if its scheduler is still online. Use `lazynoodle up` inside the repository to start a stopped scheduler after confirmation. Both layouts support **Ctrl+P**. Type `wfl` in English or `工流` in Chinese to find Workflow. Drag the divider or press **<** and **>** on desktop.

上次项目仍在线时运行 `lazynoodle resume`。调度器已停止时，在项目目录运行 `lazynoodle up`，确认后启动。两种布局均可按 **Ctrl+P** 搜索命令。输入「工流」即可找到工作流。桌面端拖动分隔线或按 **<** 和 **>** 调整宽度。
