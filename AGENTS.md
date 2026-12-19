## AI-Assisted Contributions

Pat accepts AI-assisted contributions under the [AI Policy](AI_POLICY.md), which is authoritative. In short:

- An agent acting without meaningful, task-specific human supervision must stop. Do not open issues or pull requests, post comments, submit reviews, approve changes, or request changes. Broad goals such as "find bugs", "improve the project", or "get some pull requests merged" do not count as supervision, even if a human started the task or checks in occasionally.
- A human must review the work, understand it, and be able to explain it during review. AI tools may help a human review, but the human must read, edit, and post the review. Do not review a pull request or reply to review comments on a human's behalf.
- Commit messages must not credit or promote AI tools, and must not include `Co-Authored-By`, `Assisted-by`, `Generated-by`, or similar lines naming a third-party tool. The commit author is the person submitting the work. Disclose AI assistance in the pull request description.

## Build, Test, and Verification

- **Full build/verification:** `./make.bash`. It downloads dependencies, runs `go test` (including `github.com/la5nta/wl2k-go/...`), then builds the binary. Use `SKIP_TESTS=1 ./make.bash` to skip tests.
- **Quick checks:** `go build`, `go test ./...`, `go vet ./...`.
- **Run a single test:** `go test ./app -run ^TestReadRigsFromEnv$` (include the package path; the pattern alone only runs in the current package).
- **CI order:** `go vet ./...` -> `go tool govulncheck ./...` -> `./make.bash`. Run the same order before submitting.
- **Linux/AX.25:** on Linux with cgo, `make.bash` adds the `libax25` build tag and links against libax25. Run `./make.bash libax25` first to download and compile a static copy into `.build/`, or set `CGO_LDFLAGS` to an existing `libax25.a`. Without the tag, the default AX.25 engine is AGWPE rather than Linux native.
- **Local wl2k-go changes:** core Winlink/B2F protocol code lives in `github.com/la5nta/wl2k-go`. To build against a local checkout, clone it next to this repo and add `replace github.com/la5nta/wl2k-go => ../wl2k-go` to `go.mod`, then run `go mod tidy`. Do not commit the resulting `go.mod`/`go.sum` changes; submit wl2k-go changes first.
- **Other make targets:** `./make.bash web` rebuilds web assets (via Docker); `./make.bash embed` refreshes embedded propagation/CMS data from the network (only when intentionally updating those files); `./make.bash pre-release` runs web build + embed + govulncheck.
- **Packaging:** Debian uses `dpkg-buildpackage -d -us -uc`; macOS uses `pkgbuild` and `productbuild` (from the Xcode Command Line Tools) via `osx/make.bash`, and `./make.bash` then emits an unsigned `.pkg`.

## Architecture

- `main.go` parses global flags and dispatches to the command registry in `cli/commands.go`. CLI handlers live in `cli/`.
- `app/` is the core shared by the CLI and API: `App.Run`, config loading, mailbox, transports, scheduler, and event log. `api/` is the HTTP/WebSocket API; `web/` serves the UI. Core Winlink/B2F protocol code lives in the separate `github.com/la5nta/wl2k-go` module.
- `cfg/` holds the JSON config schema, defaults (`cfg.DefaultConfig`), and platform-specific AX.25/Pactor engine selection. `internal/` contains private helpers.
- Config is JSON on disk, with defaults applied by `app.LoadConfig`. Environment variables prefixed with `PAT_` override config values (for example `PAT_MYCALL`, `PAT_HTTPADDR`, `PAT_HAMLIB_RIGS_*`).
- Default config, data, state, and log paths come from XDG directories (`internal/directories`). Run `go run . env` to print the resolved paths and relevant environment variables.
- Running commands creates config/mailbox/log files and truncates the log. For tests or experiments, use `--config`, `--mbox`, `--forms`, `--log`, `--event-log`, or isolated `XDG_CONFIG_HOME`/`XDG_DATA_HOME`/`XDG_STATE_HOME` values rather than touching a real Pat installation.

## Web UI

- `web/src/` is the source; `web/dist/` is tracked build output embedded into the Go binary via `//go:embed dist/**`. Editing `web/src` alone does not change the Go binary.
- Rebuild assets with `bash web/make.bash` from the repo root. It builds inside Docker, so no local Node/npm install is needed.
- Dev server: `bash web/make.bash dev` serves on port 8081. Run Pat with `PAT_WEB_DEV_ADDR=http://localhost:8081 go run . http` to proxy assets and templates to webpack.
- Use the dev server to check a web change without modifying tracked `web/dist/`. Do not hand-edit `web/dist/`; regenerate it.

## Conventions

- Base changes on the `develop` branch, not `master`.
- Config structs are suffixed with `Config`; JSON tags are snake_case.
- JavaScript modules are ES6 classes: use the constructor for state/dependencies and `init()` for DOM/event setup. Do not set properties to `null` in the constructor when `init()` will assign them.
- Commit messages: imperative subject of at most 50 characters, blank line, then a body wrapped at 72 characters. Reference issues with `See #123` or `Fixes #123`.
- Run `gofmt` before committing.
