# LazyNoodle

[简体中文](README.zh-CN.md)

A keyboard-driven terminal dashboard for [Noodle](https://github.com/poteto/noodle). Follow a task through the workflow graph, inspect its logs and Git diff, and review the result without leaving the terminal.

## Try it locally

Build with Go 1.25 or later. Use Git and lsof on PATH. Start your compatible Noodle scheduler separately in a trusted project with a .noodle.toml file.

```sh
go build -o bin/lazynoodle ./cmd/lazynoodle
bin/lazynoodle --project-dir /path/to/project --lang en
```

Press **3** for the workflow, **[** or **]** to switch tabs, **n** for a new task, **?** for help and **Esc** to go back. **q** detaches the dashboard. Submitting tasks and approving reviews can change the project.

Language selection follows --lang, LAZYNOODLE_LANG, then the system locale. Use en, zh or auto. Task titles, reports and logs retain their original text.

## Compatibility

This client attaches to a running loopback server. It does not install agents or start the scheduler. Tested on macOS with a local Noodle Jet build. Compatibility with stock upstream releases is unverified.

Run `go test ./...` and `go vet ./...` before contributing. Derived from Lauren Tan’s Noodle under the [MIT license](LICENSE).
