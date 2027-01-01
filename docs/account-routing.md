# Account routing / 多账号路由

Run from a trusted project. Use an existing OpenFactory v1 `accounts --json` export and separate, already configured CLI homes. The account name must match the export exactly. This is a local mapping. LazyNoodle does not sign in, verify the identity behind a home, read credential files or refresh the export.

请从可信项目目录运行。使用 OpenFactory 的 `accounts --json` v1 导出文件，每个账号对应一个已单独登录的 CLI 配置目录。名称须与导出值完全一致。请自行核实账号与目录的对应关系。LazyNoodle 不登录、不读取凭据文件、不验证目录背后的账号身份，也不会代为更新快照。

## Configuration / 配置

Keep the file, snapshot and profile directories outside the project. Use absolute paths owned by your user, with no group or world write access and no final symlinks. Use private directories and files. Do not put secrets here. Replace the paths below and omit providers you do not use.

配置、快照与账号目录放在项目外，使用当前用户拥有的绝对路径。末级不能是软链接，组和其他用户不能有写权限。建议放在私有目录里。不要写入密钥。替换下面的示例路径，可删去不用的执行者。

```toml
snapshot = "/Users/me/.config/lazynoodle/accounts.json"

[[profiles]]
provider = "codex"
name = "dev"
home = "/Users/me/.config/profiles/dev"

[[profiles]]
provider = "codex"
name = "backup"
home = "/Users/me/.config/profiles/backup"

[[profiles]]
provider = "claude"
name = "review"
home = "/Users/me/.config/profiles/review"

# Optional / 可选
# [pin]
# codex = "dev"
```

## Project hub editor / 项目中心编辑

From a trusted project root, use an existing private directory outside the project. Start with a fresh export (at most 15 minutes old). The second command reopens a saved configuration.

从可信项目根目录运行。请事先在项目外准备私有目录和 15 分钟内导出的账号快照。第一次用第一条命令，保存后可用第二条重新打开。

```sh
lazynoodle projects --accounts "$HOME/.config/lazynoodle/accounts.json" --routes "$HOME/.config/lazynoodle/routes.toml"
lazynoodle projects --routes "$HOME/.config/lazynoodle/routes.toml"
```

In **5 Usage** press **e**. Choose an account with ←/→ and press Enter to type or paste its absolute CLI home. Enter accepts the draft, Ctrl+U clears the field. Accepting an empty field removes that mapping. Use **f** to pin, **a** for automatic selection per provider and **p** for a fresh preview. **s** then **y** rewrites the TOML without comments. Esc cancels an edit or confirmation, then closes the editor and discards unsaved changes. Saving requires an eligible account for every configured provider. A running router already using this file can see changes on its next invocation. The editor never launches agents.

在 **5 用量** 按 **e**。用 ←/→ 选账号，按 Enter 输入或粘贴已登录的 CLI 配置目录绝对路径，回车写入草稿。Ctrl+U 清空后回车可移除映射。**f** 固定当前账号，**a** 恢复该执行者的自动选择，**p** 重新读取快照预览。**s** 后按 **y** 重写 TOML，不保留注释。Esc 取消输入或确认，再退出编辑器时丢弃未保存的修改。每个已配置的执行者都需要可用账号才能保存。已有路由若正在使用此文件，下次调用时可读取变更。编辑器不会启动 Agent。

## Preview / 仅预览

```sh
routes="$HOME/.config/lazynoodle/routes.toml"
lazynoodle route --config "$routes" codex
lazynoodle route --config "$routes" --account dev codex
lazynoodle route --config "$routes" claude
```

The order is explicit `--account`, then the provider's `[pin]`, then automatic selection. Only signed-in profiles with usable windows qualify. Each account's score is its lowest remaining window percentage. Auto selects the highest score above 5%, breaking ties by file order. A pin may use the last 5%, but never switches accounts on failure. Missing limits, exhausted windows and expired RFC 3339 reset times disqualify an account. Free-text resets are not interpreted. Snapshots must be at most 15 minutes old by modification time. Concurrent launches may select the same account. No capacity is reserved.

优先使用命令行指定的账号，其次使用配置中的固定账号，最后自动选择。只考虑已登录且有可用额度的账号，按每个账号剩余比例最低的窗口评分。自动选择评分大于 5% 的最高者，同分按配置顺序。指定账号可以使用最后 5%，但失败时不会改用其他账号。缺少额度、用尽或已过 RFC 3339 重置时间的账号不会入选，不推断非标准文本时间。快照修改时间距今不能超过 15 分钟。并发任务可能选中同一账号，不会预留额度。

## Execution / 执行

```sh
lazynoodle route --config "$routes" --exec codex --version
lazynoodle route --config "$routes" --account review --exec claude --version
lazynoodle up --routes "$routes"
```

Only `--exec` launches a provider directly. Arguments after the provider go to its CLI. The child receives `CODEX_HOME` or `CLAUDE_CONFIG_DIR`. Common inherited API keys and token overrides are removed. Other provider settings, plugins and keychains can still affect authentication. Direct execution does not provide scheduler review.

Use `up --routes` for a **new** [managed scheduler](bootstrap.md) with stock Noodle v0.1.5. Every Codex or Claude invocation through its review shim rechecks the file. Configure every provider you intend to use, including reviewers. A missing eligible account stops that invocation. Existing schedulers cannot be switched in place. Jet and AGY are not automatically configured.

只有加 `--exec` 才会直接启动执行者，执行者名称后的参数原样传给 CLI。子进程使用 `CODEX_HOME` 或 `CLAUDE_CONFIG_DIR`，清除常见继承密钥和令牌变量。其他 CLI 设置、插件和钥匙串仍可能影响身份。直接执行不经过调度器审核。

`up --routes` 适用于使用原版 Noodle v0.1.5 **新启动**的[受管调度器](bootstrap.md)。每次通过审核包装脚本启动 Codex 或 Claude 都重新读取配置和快照。请配置所有将使用的执行者，包括审核者。没有符合条件的账号时该次调用停止。不支持给运行中的调度器切换路由，也不会自动配置 Jet 或 AGY。

## Jet 8 worker integration / Jet 8 任务接入

For a trusted Jet 8 launcher that captures absolute `JET_CODEX` and `JET_CLAUDE` paths before prepending its guards to PATH, add this **after** the existing session, worktree, branch and CLI checks, immediately before the final `exec "$cli" "$@"` in the Codex and Claude wrappers. Keep the original exec for launches without routing. Set both variables only for a new launcher process. Jet retains responsibility for review and merge policy.

适用于在修改 PATH 前保存了 `JET_CODEX`、`JET_CLAUDE` 绝对路径的可信 Jet 8 启动器。在 Codex 和 Claude 包装脚本中，保留会话、工作树、分支和 CLI 检查，在最后的 `exec "$cli" "$@"` 之前加入以下代码。保留原执行行供未开启路由时使用。审核和合并仍由 Jet 管理。

```sh
if [ -n "${LN_ROUTES:-}" ]; then
  exec "${LN_ROUTE_BIN:?}" route --config "$LN_ROUTES" --exec --jet-worker "${0##*/}" "$@"
fi
```

Example for a new scheduler after checking configuration and stopping any previous instance. Use absolute paths. / 检查配置并确认旧实例已停止后，仅为新启动的调度器设置以下两个绝对路径。

```sh
LN_ROUTE_BIN="/absolute/path/to/lazynoodle" \
LN_ROUTES="$HOME/.config/lazynoodle/routes.toml" \
  ./.noodle/start-develop
```

The router selects on each invocation and keeps Jet's Git guard on PATH. Invalid worker context or missing profiles stop the invocation. This method does not enable AGY routing or change the version checks in `up`.

每次调用重新选取账号，保留 PATH 中的 Git 保护脚本。任务上下文无效或无可用账号时停止该次调用。AGY 继续原有流程，`up` 的版本检查不变。
