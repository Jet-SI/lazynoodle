# 启动向导 / Bootstrap

```sh
lazynoodle init --lang zh
lazynoodle up --project-dir /path/to/project --lang en --v2
```

## 中文

在交互终端中使用可信的 Git 项目根目录。默认使用当前目录，可指定一次
`--project-dir DIR`。语言支持 `zh`、`en`、`auto` 和环境变量
`LAZYNOODLE_LANG`。仅 `up` 支持 `--v2`。

- `init` 展示项目路径和 PATH 中的 noodle、codex、claude、agy。仅查找可执行文件，不验证登录或模型权限。输入 `y`、`yes` 或 `是` 并回车才会新建权限为 0600 的 `.noodle.toml`。已有文件不会被覆盖。设置 `mode = "supervised"` 和 `server.enabled = true`，路由沿用 Noodle 默认值。启动前请核对执行者与模型。
- `up` 缺少配置时先询问是否创建。取消后续启动会保留已确认创建的文件。连接需要 lsof。向导核对项目锁、进程的本机监听端口与快照，已在线时直接打开看板，按 `q` 退出后原调度器继续运行。
- 离线时，只允许启动显式配置为 supervised 的项目。请检查 PATH、项目适配器、脚本和待处理任务。向导不调用项目启动脚本，也不发送任务。单独确认后会在项目根目录运行 `noodle start`，调度器本身可能执行脚本、派发任务、修改文件并产生费用。直接回车取消。
- 本次启动的前台调度器由向导管理。看板退出、启动超时（约 20 秒）或中断时，向导向子进程发送 SIGINT，等待 5 秒后必要时强制停止。停止调度器无法撤销任务或费用，也不保证停止外部执行者。需要持续运行时请独立管理调度器，再用 `up` 连接。

配置、运行目录和锁不能使用符号链接。遇到锁冲突、无法验证在线状态或启动异常时，
检查终端提示并运行 `lazynoodle doctor --project-dir DIR`。不要删除活动锁或反复启动。

## English

Use an interactive terminal in a trusted Git root, or pass one `--project-dir DIR`.
Select `en`, `zh` or `auto` with `--lang` or `LAZYNOODLE_LANG`. Only `up` accepts `--v2`.

- `init` lists executable paths for noodle, codex, claude and agy without running them.
  Type `y`, `yes` or `是` and press Enter to create a new private (0600) `.noodle.toml`
  with `mode = "supervised"` and `server.enabled = true`. Existing files are never overwritten.
  Check Noodle's default provider, model and credentials before starting.
- `up` offers initialization first if needed. Declining startup keeps the new file.
  With lsof, the dashboard checks the project lock owner, loopback listener and snapshot.
  Pressing `q` leaves an existing scheduler running.
- Offline startup requires explicit supervised mode and separate confirmation. Enter
  alone cancels. Review PATH, adapters, scripts and pending work first. The wizard
  runs only the scheduler command `noodle start` in the project root for startup.
  Noodle may run scripts, dispatch work, modify files and incur charges.
- On dashboard exit, interruption or startup timeout (about 20 seconds), the wizard
  sends SIGINT to its own foreground scheduler and kills it after five seconds if needed.
  This cannot undo work or charges and may leave external workers running.
  Manage the scheduler separately for persistent operation.

Avoid symlinks for the config, runtime directory and lock. If startup fails or the lock
is busy and the scheduler cannot be verified, run `lazynoodle doctor --project-dir DIR`.
Keep active locks intact.
