# Agent Factory · v3.0

[中文](#中文)

Use a supervised Noodle project with a verified review-capable scheduler. Open **n**, enter a goal including constraints and acceptance criteria, press **F5**, then **Enter** for a plan. In a built-in Team preview, edit assignments and worker models with **e**, then press **a** or tap **AF**. Each task must declare its write paths or an explicit empty list for read-only work. Custom workflows, work tickets and the read-only Open Factory manifest inspector are separate. Managed Noodle supports Codex and Claude. Select supported providers before enabling Factory.

## Before Enter

- Read each line as role, primary provider/model [reviewer] → backup provider/model [reviewer]. A missing arrow means no fallback. A third provider is preferred. With two providers the roles may swap. A custom model can fall back to its provider default if no other provider qualifies. Press **a** to leave Factory before editing assignments.
- **c**, **l**, **y** cycle the Codex, Claude and AGY limits independently from 1 to 6. These pace this Team only. Active sessions and submitted work occupy slots. The scheduler's overall limit still applies. **m** cycles 120, 240, 30 and 60 minutes. **F4** sets the reported spend threshold. Missing usage can understate spend. Limits stop new work and do not cancel active commands.
- Project evidence uses up to 20 recent sessions per role and provider. Counts describe known execution outcomes, not correctness. Fewer than five known results are inconclusive. A pass rate below half with five or more results prompts reconsideration and excludes a backup. Up to 128 order-to-role bindings travel with the private project checkpoint. No model responses are added to that index.
- **Enter** authorizes the displayed routes, including sharing the original prompt and existing upstream handoff with backups. The worker keeps the goal, graph, budget, dispatch intent and decisions on disk. Reviewer work has priority, then the longest unfinished dependency chain. Replanning preserves scope and dependencies and can change the providers of unsent steps. It does not ask a model to invent new objectives.

## Recovery and supervision

Automatic switching requires a matching failed execution, a scheduler diagnostic for quota, rate limits, service, network or timeout, and an audited original Git worktree with no detected changes or unique commits. Reports alone cannot trigger a switch. Each step gets at most one route switch. Before dispatch the worker rechecks the source. Ignored files and external side effects are outside this check.

**F8** shows incidents. **F5** shows the Team and its original tree when available. With a clean, uniquely committed failed attempt and a backup available, press **r**, inspect the hash, then **Enter** to share a read-only reference. The new worker must verify relevant changes in a fresh tree. Nothing is automatically copied or merged. Missing, dirty, conflicting or ambiguous sources require manual inspection. Save uncommitted work before taking further action. An exhausted route stops the run.

Reopen the dashboard against the same scheduler to resume. A different scheduler or an unacknowledged dispatch requires reconciliation. **X** stops further dispatch. Passing peer review must match the worker session and commit. Use the existing verification panel for configured checks, then review the diff and merge manually. Optional automatic checks require separate approval for replacement IDs. These are client-side controls.

## 中文

在支持独立审核的监督模式下，按 **n** 写目标、范围和验收条件，按 **F5 → Enter** 请求规划。在内置 Team 分工预览中按 **e** 选执行者和模型，再按 **a** 或点「工厂」。每步须声明写入路径，只读任务填空列表。托管模式支持 Codex 和 Claude。自定义工作流、工单及只读的 factory inspect 保持原有行为。

- 每行按「角色 主执行者/模型 [审核者] → 备选/模型 [审核者]」阅读。没有箭头表示没有备选。优先选第三方，两家可交换角色。没有可用替代方时，自定义模型可回到同一执行者的默认模型。再按 **a** 关闭工厂后可编辑分工。
- **c / l / y** 分别调整 Codex、Claude、AGY 并发，默认 1，最多 6。计入活动会话和本团队已派发任务，同时遵守总并发。**m** 切换 120、240、30、60 分钟，**F4** 调费用上限。缺报会低估费用。到限停止新派发，已启动的任务继续运行。
- 每个执行者与角色取本项目最近 20 条会话，展示已知执行结果。少于 5 条视为证据不足。至少 5 条且通过率低于一半时提示调整，并排除该备选。项目私有检查点保留最近 128 条订单角色映射。执行通过率不能代替代码审核。
- **Enter** 授权所列备选接收原任务和已有上游交接。优先审核，再优先安排未完成依赖链最长的步骤。重排只调整未完成工作的执行顺序和授权路由，保留已完成工作、范围和依赖。
- 调度器明确报告额度、限流、连接、服务故障或超时，且原工作树核验干净、没有独有提交时，才允许自动切换，每步最多一次。模型报告不能触发。Git 忽略文件和外部操作不在核验范围内。
- **F8** 看异常，**F5** 查团队现场。原工作树干净但有独有提交且存在备选时，按 **r** 查看提交号，按 **Enter** 授权新执行者在新工作树只读参考。不会自动复制或合并。未提交、冲突、证据缺失或备选用尽时停下，先人工核对并保存成果。
- 重开看板并连接同一调度器可继续。调度器变化或上次派发未确认时需要人工核对。**X** 停止后续派发。独立审核绑定执行会话和提交，按项目配置验收，再由人检查差异并合并。替代订单的自动验收需单独授权。这些限制只作用于当前客户端。
