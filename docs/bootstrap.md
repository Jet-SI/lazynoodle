# 启动向导 / Bootstrap

```sh
lazynoodle init --lang zh
lazynoodle up --project-dir /path/to/project --lang en
```

## 中文

在 `lazynoodle welcome` 按 **3** 检查环境，按 **4** 初始化或启动。诊断报告中按 **u** 可沿用路径进入启动向导。启动失败后按 **d** 检查，按 **u** 重试。先核对路径，再按 Enter 继续。

在交互终端中使用可信的 Git 项目根目录。默认使用当前目录，可指定一次
`--project-dir DIR`。语言支持 `zh`、`en`、`auto` 和环境变量
`LAZYNOODLE_LANG`。

- `init` 展示项目路径和 PATH 中的 noodle、codex、claude、agy。仅查找可执行文件，不验证登录或模型权限。输入 `y`、`yes` 或 `是` 并回车才会新建权限为 0600 的 `.noodle.toml`。已有文件不会被覆盖。设置 `mode = "supervised"` 和 `server.enabled = true`，在 `.noodle/skills` 下补齐 schedule 和 execute，优先选择 Codex，其次 Claude。启动前请核对执行者与模型。
- `up` 缺少配置时先询问是否创建。取消后续启动会保留已确认创建的文件。连接需要 lsof。向导核对项目锁、进程的本机监听端口与快照，已在线时直接打开看板，按 `q` 退出后原调度器继续运行。
- 离线时，只允许启动显式配置为 supervised 的项目。请检查 PATH、项目适配器、脚本和待处理任务。向导不调用项目启动脚本，也不发送任务。单独确认后会在项目根目录运行 `noodle start`，调度器本身可能执行脚本、派发任务、修改文件并产生费用。直接回车取消。
- 本次启动的前台调度器由向导管理。看板退出、启动超时（约 20 秒）或中断时，向导向子进程发送 SIGINT，等待 5 秒后必要时强制停止。停止调度器无法撤销任务或费用，也不保证停止外部执行者。需要持续运行时请独立管理调度器，再用 `up` 连接。

配置、运行目录和锁不能使用符号链接。遇到锁冲突、无法验证在线状态或启动异常时，
检查终端提示并运行 `lazynoodle doctor --project-dir DIR`。不要删除活动锁或反复启动。

## English

In `lazynoodle welcome`, press **3** to check setup or **4** to set up or start a project. From diagnostics, **u** opens setup with the same path. After a startup error, press **d** to diagnose or **u** to retry. Review the path before pressing Enter.

Use an interactive terminal in a trusted Git root, or pass one `--project-dir DIR`.
Select `en`, `zh` or `auto` with `--lang` or `LAZYNOODLE_LANG`.

- `init` lists executable paths for noodle, codex, claude and agy without running them.
  Type `y`, `yes` or `是` and press Enter to create a new private (0600) `.noodle.toml`
  with `mode = "supervised"` and `server.enabled = true`. Existing files are never overwritten.
  Missing schedule and execute skills are created under `.noodle/skills`. The wizard prefers Codex, then Claude. Check credentials before starting.
- `up` offers initialization first if needed. Declining startup keeps the new file.
  With lsof, the dashboard checks the project lock owner, loopback listener and snapshot.
  Pressing `q` leaves an existing scheduler running.
- Offline startup requires explicit supervised mode and separate confirmation. Enter
  alone cancels. Review PATH, adapters, scripts and pending work first. The wizard
  checks the scheduler version and Git checkout before running `noodle start`.
  Noodle may run scripts, dispatch work, modify files and incur charges.
- On dashboard exit, interruption or startup timeout (about 20 seconds), the wizard
  sends SIGINT to its own foreground scheduler and kills it after five seconds if needed.
  This cannot undo work or charges and may leave external workers running.
  Manage the scheduler separately for persistent operation.

Avoid symlinks for the config, runtime directory and lock. If startup fails or the lock
is busy and the scheduler cannot be verified, run `lazynoodle doctor --project-dir DIR`.
Keep active locks intact.


## 托管审核 / Managed review

上游 Noodle v0.1.5 的 supervised 模式允许自动合并。请在已有初始提交的干净仓库中用 `lazynoodle up` 启动本地进程。确认启动后，向导预建 `.worktrees`，按需追加 Git 本地 `info/exclude`，不修改项目的 `.gitignore`。旧配置不会自动迁移。用 `doctor` 检查默认执行者和 `skills.paths` 下的 schedule、execute。

托管启动仅支持上游 v0.1.5 的默认本地 Codex 和 Claude CLI 路径。临时启动脚本在执行前登记阻塞消息，失败时不启动执行者。无改动且无其他阶段消息的任务可直接完成。有改动时按 `5`、`d` 检查差异，再按 Esc、`m`、Enter 确认。新配置首行的手动队列标记让自动调度轮询在本机等待，删掉该标记或使用已有配置可能调用付费规划器。

这个机制依赖调度器读取阶段消息，不能隔离恶意脚本、直接操作 Git 的执行者或其他客户端。保留执行者自身的权限检查。外部连接仅对已验证的 Jet.8 构建开放派发。已运行的任务不会被本工具接管或暂停。

Stock Noodle v0.1.5 can merge in supervised mode. Run `lazynoodle up` in a clean repository with an initial commit. After confirmation, the wizard prepares `.worktrees` and appends missing local Git exclusions to `info/exclude`. Existing configuration stays intact. Run `doctor` to check provider availability and the schedule and execute skills.

Managed startup supports stock v0.1.5 with the default local Codex and Claude executables. A temporary launcher registers a blocking stage message before running the worker. Registration failure stops dispatch. Clean tasks with no other stage messages can finish directly. Use `5` and `d` to inspect changes, then Esc, `m` and Enter to merge. The first-line manual queue marker in new configurations keeps scheduling polls local. Older configurations or removal of that marker may trigger paid planning.

Review relies on the scheduler reading stage messages. It cannot contain malicious scripts, direct Git writes or actions by other clients. Keep provider permissions scoped. External dispatch requires the verified Jet.8 build. Attaching does not stop existing tasks.

### 启动排查 · Startup troubleshooting

如果 `up` 提示版本不兼容，在同一个终端运行 `which noodle` 和 `noodle --version`。托管启动要求输出恰好为 `v0.1.5`。如果项目已有独立运行的调度器，直接运行 `lazynoodle` 连接。看板无法确认人工审核机制时会阻止派发。

If `up` reports a version mismatch, run `which noodle` and `noodle --version` in the same shell. Managed startup expects exactly `v0.1.5`. If a project scheduler is already running, use `lazynoodle` to attach. Dispatch stays blocked unless the dashboard can verify manual review.
