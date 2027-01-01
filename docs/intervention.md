# F5 团队介入 / Team intervention

## 主控接入 / Integration

在 `Workspace.Update` 的 `if w.teamOpen` 分支中，将以下判断放在
`cmd := w.teamKey(v)` 前。仅在 F5 面板处理大写键，编辑分工时仍由编辑器接收输入。

In the F5 branch of `Workspace.Update`, insert this check before
`cmd := w.teamKey(v)`. Keep the uppercase key string intact.

```go
if w.interventionKey(v.String()) {
    return w, nil
}
```

将非空的 `w.interventionHint()` 放在团队面板常驻操作提示中。暂停时保留阶段名称，
同时展示暂停提示。无需额外启动 worker 或调用派发函数。

Show a nonempty `w.interventionHint()` alongside the phase in the persistent
team controls. No extra worker launch or dispatch call is needed.

## 操作 / Controls

- **P** 在规划中或执行中暂停后续派发，再按继续。仅影响当前团队。已写入派发意图的请求和运行中的任务继续，仍记录完成、失败和审查状态。规划完成后进入预览，仍需 Enter 确认。X 停止后不能用 P 恢复。
- **C** 在确认规划前或分工预览时切换摘要共享，默认关闭。以按 Enter 确认的面板选择为准。开始执行后不可切换。
- **P** pauses new admissions during planning or execution. Press again to resume. Admitted requests and running tasks continue. Planning still ends at a manual preview. P cannot undo X.
- **C** toggles summary sharing before planning or in preview. It defaults to off. Enter commits the panel selection. Execution locks the choice.

暂停与派发共用项目状态锁。写入前校验计划、调度器、阶段和面板显示的暂停状态，只修改最新检查点的暂停位。后台继续持有 worker 租约。迟到的确认保留暂停状态，未确认的派发不会重放。

Pause and dispatch share the project state lock. The worker retains its lease.
A stale panel cannot overwrite newer job state. A late acknowledgement preserves
the pause, and an unconfirmed request is never replayed.

## 摘要范围 / Summary scope

仅向直接依赖该结果的执行者传递。已审查任务取匹配提交且通过的审查摘要。未审查任务只取同一订单成功终态会话最终报告中首个行首 `HANDOFF:` 后的单行内容。缺失时跳过，不回退到完整报告、原始日志或工具输出。每项最多 160 个 Unicode 码点，最多五项。摘要作为外部数据用 JSON 字符串引用，不授予权限。重试和返工沿用首次提示。摘要会进入下游提示和检查点，敏感任务请保持关闭。

Only direct dependents receive summaries. Reviewed work uses a passing summary
for the matching commit. Otherwise the successful order's final report must
supply a separate `HANDOFF:` line. Missing evidence is skipped. No raw logs
or full reports are copied. Each of up to five entries is limited to 160 Unicode
code points and quoted as external data. Retries and revisions reuse the original
prompt. Keep sharing off for sensitive work because prompts persist in checkpoints.
