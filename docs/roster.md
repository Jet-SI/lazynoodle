# 团队分工预设 / Team rosters

在 F5 的「检查分工」按 `e`。每个槽保存整份草稿，按当前步骤编号匹配，跨项目可用。

| 按键 | 操作 | Action |
| --- | --- | --- |
| `A` / `B` / `C` | 保存到对应槽。已有预设时再按同一键确认覆盖 | Save the entire draft. Repeat the same key to replace an existing slot |
| `a` / `b` / `c` | 载入对应槽，仅修改草稿 | Load a slot into the draft |
| `m` / `Tab` | 输入模型 / 返回分工。输入时大小写字母均为模型文本 | Edit model / return to assignments. Letters type normally in model input |
| `Enter` | 应用到预览 | Apply draft to preview |
| `Esc` | 放弃草稿，已保存的预设保留 | Discard draft and keep saved slots |

例如，编辑三步计划后按 `A`。下次编辑另一份三步计划时按 `a`。若用 `J/K` 调过顺序，请按新编号核对。任务数不符或配置无效时，整份草稿保持原样。按 Enter 回到预览，逐项核对「执行者 → 复核者」、执行模型和依赖。复核使用默认模型。只有在预览再次按 Enter 才会请求派发，原有监督模式和费用检查仍生效。

In F5 **Check assignments**, press `e`. For example, save a three-step draft with `A` and reuse it with `a` in another three-step draft. Slots are shared across projects and match by current step number, including after a `J/K` move. A different step count or an invalid slot leaves the entire draft unchanged. Press Enter to inspect each worker → reviewer pair, worker model and dependencies. Reviews use the default model. Only a separate Enter in preview requests dispatch, subject to the existing supervision and budget checks.

## 本地存储 / Local storage

文件位于 `$XDG_CONFIG_HOME/lazynoodle/roster-{a,b,c}.json`，未设置时使用 `~/.config/lazynoodle/`。每项仅有执行者、执行模型（空字符串代表默认）和复核者。任务内容、角色、文件路径、依赖、预算和订单 ID 均不写入。预设由应用维护，格式损坏时不会覆盖，请先移走损坏文件再保存。

Each slot is an app-managed JSON file under the user configuration directory above. It stores only worker, model (empty for default) and reviewer. No task text, roles, paths, dependencies, budget or order IDs are saved. Move a malformed file aside before saving again.

支持 / Supported: `codex`, `claude`, `agy`. 执行和复核必须不同。模型 ID 沿用编辑器校验规则，不在线检查可用性。 Workers and reviewers must differ. Model IDs use the editor's syntax checks. Availability is not checked online.
