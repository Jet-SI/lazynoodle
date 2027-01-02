<p align="center"><img alt="LazyNoodle" width="76" src="docs/logo.svg"></p>

# LazyNoodle

[简体中文](README.zh-CN.md) · [Releases](https://github.com/Jet-SI/lazynoodle/releases) · [Contributing](CONTRIBUTING.md) · [Screenshot](docs/workflow.png)

**Track coding agents, spot quiet sessions, and review Git diffs in one terminal.**

LazyNoodle is an open-source, Lazygit-style dashboard for [Noodle](https://github.com/poteto/noodle). The workflow graph highlights quiet stages. Select a task awaiting review to see exactly what changed in its Git worktree.

**[v3.0 · Agent Factory](docs/agent-factory.md)** — Press **a** in Team plan preview to inspect model fallback, per-provider limits and recovery before dispatch. You retain final merge approval.

```sh
brew install Jet-SI/tap/lazynoodle
lazynoodle demo
```

**Try it offline.** Press **F8** (**8** on narrow screens) to see how long Codex has been quiet. Press **Esc → 5 → d** to inspect a sample diff. The demo uses simulated sessions. No Noodle installation, model account, or API calls required.

![Workflow graph, task editor and diff with sample sessions](docs/demo.gif)

[Connect a real project](#start-in-a-project) · [Demo controls](#try-it-offline) · [Watch the usage demo](docs/usage.gif)

## Install

Use the Homebrew command above on macOS or Linux. If Homebrew requires trust, inspect the [formula](https://github.com/Jet-SI/homebrew-tap/blob/main/Formula/lazynoodle.rb) first. If you trust it, run `brew trust --formula jet-si/tap/lazynoodle` and retry the installation.

Alternatively, download the macOS or Linux archive for your architecture from [Releases](https://github.com/Jet-SI/lazynoodle/releases). Check the archive against `checksums.txt` using `shasum -a 256`. Or build from a checkout with Go 1.25 or later.

```sh
go build -o bin/lazynoodle ./cmd/lazynoodle
bin/lazynoodle --version
```

## Start in a project

Install [Noodle](https://github.com/poteto/noodle#install), Git, lsof and the agents you intend to use. From a trusted Git root, run

```sh
lazynoodle up
```

Start from a clean repository with an initial commit. Confirm initialization if needed. The wizard creates a manual queue and prefers Codex, then Claude. Starting the scheduler requires a separate confirmation and can dispatch work and incur charges. Quitting stops a scheduler started by this command. An existing scheduler stays online. Attaching to an unverified scheduler allows inspection but blocks new dispatches.

Use `lazynoodle init` for configuration only, `lazynoodle resume` to return to the last online project and `lazynoodle check-update` to query GitHub. Normal startup reads only cached update information.

[Startup guide](docs/bootstrap.md) · [Practical workflows](docs/workflows.md) · [Release history](CHANGELOG.md)

[Local acceptance checks](docs/verification.md) to require fresh evidence before confirming a merge.

[Work pool · b → n](docs/work.md) · Create scoped tickets with independent review and bounded revisions.

## Try it offline

```sh
lazynoodle demo
```

Press **1** for the activity pulse and **2** for the animated graph. On a live board, ✓ or × appears briefly when an observed running task finishes or fails. On quota refresh, percentages update immediately and bars settle in half a second. Set `LAZYNOODLE_MOTION=off` to disable motion.

Try the controls offline. On a running agent, press **i → s**, enter a sample instruction and press **Enter**. Use **i → p → Enter** to pause dispatch. Select **4 · Integration checks**, press **i → r → Enter** to reassign it, then resume with **i → p → Enter**. Changes stay in the demo.

Open **2 → a** for live activity. The demo shows three parallel agents and an integration check waiting for all three. **Esc** returns to the graph. Press **r** in the demo graph to simulate Codex resuming output, then press **r** again to restore the idle alert.

Press **F8** (**8** on compact screens) to see why Codex is flagged after 2m 35s without output. Press **Esc** to return. Press **5** for Review, then **d** to inspect a sample diff. Press **Esc** to return and **q** to quit. The demo uses sample data, runs without Noodle or agents and never dispatches work. Redirecting output prints one frame.

## First launch

| `lazynoodle welcome` | `lazynoodle settings` |
| --- | --- |
| ![Welcome menu with guided startup selected](docs/welcome-en.png) | ![Language, agent, model and theme preferences](docs/settings-en.png) |

Run `lazynoodle` in an interactive terminal outside a configured project to open the menu. Use `lazynoodle welcome` to reopen it anywhere. An explicit `--project-dir` skips the menu.

Press **3** for read-only checks or **4** for guided startup. From the report, **u** opens setup with the same path.

- **1** opens the offline demo. Press **q** to return to the menu.
- **2** connects to a trusted project with a running scheduler. If it fails, press **d** to check the same path.
- **3** runs read-only diagnostics. Leave the path blank for the current directory. Press **c** to review the path, then **Enter** to connect.

Open settings offline or press **F9** on the dashboard (**9** on narrow terminals). Choose a language, theme and fallback agent/model. Press **s** to save for the next launch. [How preferences interact with project settings](docs/guide.md#preferences--个性化).

For a live project, [install Noodle and configure the project](https://github.com/poteto/noodle#install) separately. You only need the agents you plan to use.

## Managing several projects

```sh
lazynoodle projects ~/src
```

Use **1–4** or **Tab** for projects, orders, reviews and alerts, and active agent sessions. **Enter** opens the selected Noodle item without approving it. Offline projects have no live task data. Agent activity comes from scheduler snapshots and does not verify account connectivity.

`lazynoodle projects ~/src --json` reads once, including favorites and recent projects. The output contains paths and IDs but omits prompts and task text. To include [OpenFactory](https://github.com/AgentlyLabs/OpenFactory/tree/v1.35.0) tasks, save `openfactory needs --json` to a private file and pass `--openfactory FILE`. Only the version 1 `needs` array is imported (8 MiB maximum). **OF** rows are read-only.

Preview quota and daily token usage with synthetic data from the repository root.

```sh
lazynoodle projects --accounts examples/openfactory/accounts.json --usage examples/openfactory/usage.json
```

[Open the usage screenshot](docs/usage.png) · [Watch the account switch](docs/usage.gif)

**5** appears when either file is provided. Switch accounts with **←/→** and scroll with **↑/↓**. For your own data, use private exports from OpenFactory's `accounts --json` and `usage --json`. Match accounts by exact name and use exports from the same environment. Rows show reported days only. Bars are scaled to each account's peak. No login, account switching for execution or live sync is performed. Resource files are interactive only and cannot be combined with LazyNoodle's `--json`.

In **3 Needs** or **5 Usage**, press **r** to reread the corresponding local exports. **w** toggles a 15-second refresh for that view, off by default. Each view keeps its own setting while you switch tabs. The time shown is the local file modification time, or the older of the two resource files. If either resource file fails validation, the entire previous resource view is retained. Refresh does not run OpenFactory. Update the exports separately.

**Quota forecast.** Usage can show a local estimated exhaustion time before the next reset. The estimate uses the average change in the reported percentage, never token totals. It requires a signed-in account, a unique limit name, an RFC 3339 reset, and at least three readings spanning ten minutes with two increases. The account file's modification time stands in for observation time. Repeated reads do not create samples. Use fresh exports, not copies of old files.

Only the last hour is considered, at most one reading per minute. The latest must be no more than 15 minutes old. A lower percentage, a changed plan or reset, or a resource read failure restarts sampling. History is held in memory for this session. No estimate means insufficient evidence or no exhaustion projected before reset, not a guarantee of remaining capacity.

Use [account routing](docs/account-routing.md) to preview a Codex or Claude profile, pin one account or select by remaining quota. Routing is opt-in.
Open the Usage tab with `projects --routes FILE` and press **e** to edit profiles and preview routing. For a new file also pass `--accounts FILE`.

Star a project with **s** or open an online dashboard with **Enter**. In **F5**, preview dependency waves, edit models per step and retry eligible failed work. Use **F10** for seven days of usage, **t** in logs to isolate tool calls and **/** in diffs to filter changes.

[Team controls, themes, GitHub drafts and custom agents](docs/v1.3.md) · [Import and export](docs/templates.md) · [Example repository](https://github.com/Jet-SI/lazynoodle-workflows)

## Connect

Run `lazynoodle guide --lang en` for an offline walkthrough, even without a project. On the dashboard, **F1** shows the first steps and **Tab** switches to the full shortcut list.

Run `lazynoodle doctor` from the project root for read-only checks of local tools, configuration, scheduler connectivity and session usage. Press `1` for health and coverage. Missing prices stay unknown.

Use a trusted Noodle project with Git, lsof, a root `.noodle.toml` and a running loopback server. In an initialized project, start the scheduler in one terminal with `noodle start`. This may dispatch real work. Open another terminal in the same project and run

```sh
lazynoodle --lang en
```

LazyNoodle attaches to that process. The plain command never initializes a project or starts another scheduler. Use `--lang zh` or `LAZYNOODLE_LANG=zh` for Chinese. Auto mode checks LC_ALL, LC_MESSAGES and LANG. Task content stays in its original language.

The dashboard includes Board, Workflow, Lab, Knowledge and Review. Use **1–5** to switch workspaces, **Ctrl+P** for commands and **n** to choose a task mode. Narrow terminals switch layouts automatically. See the [operator guide](docs/guide.md) for touch controls and screen sizes.

| Key | Action |
|---|---|
| F1 / ? | Quick start / keyboard shortcuts. Tab switches between them. Esc returns to the board. |
| 1 / 2 / 3 / 4 / 5 | Board / Workflow / Lab / Knowledge / Review |
| Tab, Shift+Tab, [ and ] | Change panel or tab |
| → / Enter, ← / Esc | Read details or reports, return to the list. Use d for diffs. |
| ↑↓, j/k, Shift+←/→ | Navigate vertically, step through rows, move between siblings or dependencies |
| Node actions | Press **i** on a live graph node. **s** sends an instruction and may restart the session. **p** pauses or resumes Team dispatch. While paused, **r** reassigns eligible undispatched work. Enter confirms, Esc cancels. |
| Team recovery | In **F5**, press **r** on eligible failed work to inspect the prompt. **F7** switches provider or undoes the switch. **Enter** confirms one retry. |
| Assignment suggestions | Compare current workloads and recent results for similar tasks. **F7** applies suggestions. Press again to undo before **Enter** confirms dispatch. |
| Agent quality | **F10 → Tab** compares execution success, manual rework, median duration and total tokens. Press **r** for the last 20 sessions per agent or all history. Scroll with arrows or the wheel. |
| Execution timeline | **a → e** on the graph shows starts, waits, reassignments and stage results. Tap the activity header to cycle views. **Seen** indicates observation time. |
| Live activity | On the workflow graph press **a**, then **t** to switch between agents and the timeline. In the demo, press **r** on the graph first to see an alert clear. Use ↑↓, PgUp/PgDn or the wheel to scroll, Esc to return. Shows up to four recent tool/test events per active session and three uncommitted paths per matching worktree. Test progress requires reported events. Two minutes without output means idle, not failure. |
| Team graph | Drag the divider to resize. Shift+wheel pans sideways. PgUp/PgDn scroll the preview. Space toggles the attached request. |
| Space, z, +, t | Fold history groups or nodes, compact, fullscreen, toggle graph history |
| n, F2 | New task, cycle templates while editing |
| F5 | Plan a team task from the new-task form or inspect its progress. Enter requests a plan, then Enter approves dispatch. |
| F6 | View configured projects, select with j/k and press Enter to switch. Esc returns to the current board. |
| F8 → h | Browse past failures and likely write blocks. Enter opens a report. With an alternative available, n opens a blank task. |
| F7 / F4 | F7 applies provider suggestions before submission. In F5 use F4 to set a reported-cost threshold before dispatch. |
| e in F5 / F8 | Edit assignments and dependencies in preview. F8 monitors inactivity and offers manual takeover of eligible failed tasks. |
| F3 inside F5 | Before requesting a plan, opt in to up to two revisions per scoped task. Off by default. Merge manually. |
| F3 / F4 | Restore automatic routing in the editor / resume a saved draft from the board |
| R, V | Reuse a task or draft a peer review of a pending branch |
| l, f, d | Toggle logs, follow output, inspect a diff |
| m, c, x | Merge, request changes, reject and remove the worktree after confirmation |
| ?, Esc, q | Help, back, detach |

## Workflow

Open multiple running projects with `lazynoodle --project-dir ~/src/a --project-dir ~/src/b` and cycle with Ctrl+O. Outside team mode graph links show task ownership. Stage groups come from Noodle. Reviews drafted with V need Enter to submit. A peer reviewer needs access to the named local branch. Always check the actual diff before merging.

With a separately managed scheduler, confirmed teams continue in the background after you quit. Press F5 then X to stop further dispatch. The team graph shows dependencies.

[Preferences and operational details](docs/guide.md) cover task routing, retry limits, provider permissions and cleanup. Stock Noodle v0.1.5 can merge automatically in supervised mode. Use the [managed review flow](docs/bootstrap.md) for local Codex or Claude tasks. Rejection can discard local edits.

## Compatibility

Tested on macOS with stock Noodle v0.1.5 and a simulated local CLI for initialization, dispatch, diff and explicit merge. Multi-agent execution and review were exercised with a local Noodle Jet build. Agent availability, including AGY, depends on your scheduler. Linux binaries are cross-built. Windows is not supported.

Derived from Lauren Tan’s Noodle under the [MIT license](LICENSE). Independent project.
