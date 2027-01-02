# F5 团队介入 / Team intervention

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

开启 **C** 后，仅直接依赖该结果的执行者收到交接。审核过的任务使用与提交匹配且通过的审核摘要，未审核的任务使用成功会话最终报告中首个行首 `HANDOFF:` 的单行摘要。两者都可以从匹配的成功执行报告补充以下可选字段。

With **C** enabled, only direct dependents receive handoffs. Reviewed work uses the passing summary for the matching commit. Unreviewed work uses the first line beginning with `HANDOFF:` in a matching successful final report. In either case the same successful worker report can supply optional file and open-item fields.

```text
HANDOFF: Parser tests passed
HANDOFF_FILES: parser.go, parser_test.go
HANDOFF_OPEN: Check Windows paths; verify old config
```

最多五个前置任务。每项摘要最多 160 个 Unicode 码点，最多 8 个修改路径、4 个未决事项，每条最多 120 个码点。缺失字段跳过，不推断文件或复制日志。交接以 JSON 引用为外部数据，不授予权限。重试和返工复用原提示。提示会保存在检查点中，敏感任务请保持关闭。

Each of up to five predecessors contributes up to 160 Unicode code points of summary, eight changed paths and four open items (120 code points each). Missing fields are omitted. Paths are self-reported. No logs are copied. JSON-quoted data grants no authority. Retries and revisions reuse the original prompt. Keep sharing off for sensitive work because prompts persist in checkpoints.
