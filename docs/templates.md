# 工作流模板库 / Workflow templates

## 中文

从仓库根目录运行以下命令。可以先复制并编辑[示例库](../examples/workflows/starter.toml)，只保留需要的模板。

```sh
lazynoodle templates list
lazynoodle templates import examples/workflows/starter.toml
lazynoodle templates export my-workflows.toml
```

导入会显示整批名称和规划提示词。检查内容后输入 `yes` 或 `确认` 并回车。其他输入或直接结束输入都会取消。导入只保存模板，不会请求规划或派发任务。可用 `lazynoodle templates --lang zh list` 指定语言，也支持 `LAZYNOODLE_LANG`。

重启后，在监督模式按 **n** 输入目标，再按 **F5**。请求规划前按 **F2** 依次选择内置模板和按名称排序的自定义模板。**所选提示词会随规划请求发送给规划者**。不要填写密钥。请仔细检查第三方提示词，自定义模板无法强制只读或限制权限。

模板文件只接受非空的 `[workflows]` 字符串表。可复制以下内容到新文件。

```toml
[workflows]
"回归检查" = "先复现用户报告的问题，再规划最小修复和独立回归检查。"
```

- 用户目录为 `$XDG_CONFIG_HOME/lazynoodle`，未指定时为 `~/.config/lazynoodle`。仅使用绝对路径。导入只更新其中的 `templates.toml`，不会修改 `tui.toml`。已有模板会保留，重新编码时会移除注释。
- 列出和导出时合并两份文件的自定义模板，排除内置模板和其他偏好设置。没有自定义模板时不能导出。导出到已存在目录下的新文件，不覆盖已有路径。
- 两份文件合计最多 16 项。重名会整批拒绝，请在副本中改名或移除重复项再导入。库内保留中英文内置名称。名称最多 64 字节，单行且空格规范。提示词最多 2048 字节，可换行。禁止空白内容、终端控制序列及隐藏格式字符。
- 模板命令读取的每个文件必须是普通文件，不能是符号链接，最大 64 KiB。写入时先生成权限为 `0600` 的同目录临时文件，再原子替换模板库或通过硬链接创建导出文件。

## English

Run the commands above from the repository root. Copy the [starter library](../examples/workflows/starter.toml) and keep only the workflows you want. Use `lazynoodle templates --lang en list` or set `LAZYNOODLE_LANG` to select English.

Import previews all names and planner prompts. Type `yes` or `确认` and press Enter to save. Other answers or EOF cancel the import. Importing does not request a plan or dispatch work.

Restart LazyNoodle. In supervised mode, press **n**, enter your goal and press **F5**. Before requesting a plan, press **F2** to cycle through built-ins followed by custom workflows in name order. **The selected prompt goes to the planner.** Keep secrets out and review third-party instructions carefully. Custom prompts cannot enforce read-only access or permissions.

A library accepts only a nonempty `[workflows]` table of strings. Save this example in a new file to try it.

```toml
[workflows]
"Regression check" = "Reproduce the reported issue, then plan a minimal fix and an independent regression check."
```

- The user directory is `$XDG_CONFIG_HOME/lazynoodle`, defaulting to `~/.config/lazynoodle`. Use an absolute configuration path. Import updates only `templates.toml`, preserving existing entries. Re-encoding drops comments. It leaves `tui.toml` untouched.
- List and export combine custom workflows from both files, excluding built-ins and unrelated preferences. Export requires at least one workflow and a new filename in an existing directory. Existing paths are never overwritten.
- Both files share a 16-workflow limit. A duplicate name rejects the whole batch. Rename or remove duplicates in a copy before importing. English and Chinese built-in names are reserved in libraries. Use single-line names with normalized spacing up to 64 bytes and prompts up to 2048 bytes. Prompts may span lines. Blank values, terminal escapes and hidden formatting characters are rejected.
- Each file read by the template commands must be a regular file up to 64 KiB. Symlinks are rejected. Writes use a sibling temporary file with mode `0600`, followed by atomic replacement for imports or hard-link creation for exports.
