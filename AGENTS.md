# ykode — how to work in this repo

A terminal coding agent that talks to an OpenAI-compatible chat server (normally a
local one). One streaming path, no provider SDK, file tools confined to one project root.
`README.md` and the pages under `docs/` it links are the user-facing specification: anything a user
would notice belongs there too, in the page that covers it (settings, tools, commands and keys, …).
Those pages are short on purpose: say what a user can do, not how it is built, and name no other product
unless a feature works only with it. How it is built is `ARCHITECTURE.md`.

## Commands

```
make build     # bin/ykode, version from `git describe` through -X main.version
make check     # vet + gofmt gate + go test ./... -count=1 + lint  — this is the gate
make cover     # coverage per package
make lint      # golangci-lint: a helper nobody calls, a Close whose error nobody reads
make deps      # modules with a newer version upstream; reaches the network
make vuln      # known CVEs in these dependencies, Trivy in Docker; says so when Docker is missing
make audit     # deps + vuln
make fmt       # gofmt -w .
make release   # cross-builds the three shipped targets into dist/
make install-hooks # git checks commit subjects and v* tag names, then runs the gate
```

`make check` must be clean before work is called done. `lint` is part of `check` and succeeds when
golangci-lint is not installed: the gate must not fail because a machine lacks a third-party tool.
CI installs it, so the gate there is the strict one.

CI (`.github/workflows/ci.yml`) runs `make build check`, then govulncheck and a cross-build of the
three targets; `cd.yml` calls that same workflow and, on a `v*` tag, signs the three binaries with
keyless cosign bundles and only then publishes them, their bundles and `SHA256SUMS` as a GitHub
Release, with the tag's `CHANGELOG.md` section as its notes — a tag with no section is refused. The Go patch CI pins is the standard library
govulncheck judges, so move it together with go.mod's `go` directive, not ahead of it.

## Layout

| package | job |
|---|---|
| `cmd/ykode` | flags in, exit code out; nothing else |
| `cmd/eval` | scripted tasks against a real server, judged and counted, built from `app.Options` like a run |
| `internal/app` | one invocation end to end: settings → server → tools → agent → front end |
| `internal/config` | settings resolution and `settings.yaml`: built-ins, then file, then env, then flags |
| `internal/agent` | the loop between model and tools: turns, budget, folding, commands |
| `internal/tools` | the callable surface: read, write, edit, exec, plan, ask_user, read_earlier |
| `internal/llm` | `/v1/chat/completions` over `net/http`: request shapes, streaming, timings |
| `internal/session` | the conversation on disk, append-only, resumable byte for byte |
| `internal/skills` | the user's global Markdown skills, found at startup and loaded by `/skill:name` |
| `internal/tui` | the full-screen front end: transcript, overlays, input, status |
| `internal/cli` | the front end with no screen (`-p`): event consumer, trust prompt |
| `internal/images` | a picture shrunk and encoded for a vision encoder |
| `internal/home` | `$YKODE_HOME`, so every caller agrees on where files live |
| `internal/size` | byte counts as the words a listing would use |
| `internal/theme` | the palettes, as names and hex, so the settings and the screen read one list |

The dependency direction is one way: `app` is the only package that wires the two front ends,
`tui` and `cli` only consume `agent`'s events, and `agent` uses `tools` and `llm`, which use
nothing above them. `agent`, `tools`, `llm`, `session` and `config` never import a front end; `theme` imports nothing of ykode.

## Invariants that break quietly

- **Requests must stay byte-stable.** A server's prompt cache matches from the first token, so the
  system prompt never changes mid-session (`agent/environment.go`), the tool list never changes
  mid-session (`agent/specs.go`), and news about the date or git state travels on the newest ask,
  never in the prompt.
- **The session log is append-only** (`session/session.go`). A change to the conversation is a line
  naming a position, not a rewrite. A resume must read back exactly what the last run sent. Lines
  that change how a stored line is read raise `format`.
- **One goroutine owns the conversation while a turn runs** (`agent/agent.go`: `turnBusy`,
  `refuseDuringATurn`). Anything that changes history between turns goes through that refusal
  rather than trusting its caller.
- **The waiting rule for commands has one owner:** the table in `agent/commands.go` says which
  commands wait for a turn, and the gate in `tui/run.go` holds every one of them. Never add a
  per-handler "is a turn running" check.
- **A key is described in one place:** the knobs table in `config/catalogue.go` feeds the screen,
  the loader's strictness and the live column. A key described anywhere else is two lists that can
  disagree — and a settings file the next start refuses to read.
- **Result budgets share one arithmetic:** `tools/result.go` (`resultCap`, `ResultBytesFor`).
  Do not re-derive a cap or its cut note in a tool.
- **A tool's class is its contract** (`tools/class.go`): reads may overlap, writes and runs are
  serial, and an unknown name reads as the safe one. A tool that keeps state about its last
  result must not be a reading one (`tools.Detailed`).
- **File access is one `*os.Root`** (`tools/paths.go`): no path walks out, no symlink lands
  outside. `exec_command` is not held to that root: it runs with the user's permissions, in a short
  environment (`PATH`, `HOME`, `TERM`, `LANG` and what `tools.pass_env` names). None of this is a guardrail:
  ykode guarantees no isolation, keeps no secret from a command, and no doc may say it does. A picture the *user* names with `@path` in
  an ask is read wherever it is (`agent/pictures.go`): the path is theirs.
- **The wheel scrolls the session, or the entry a list is reading, never the prompt box**, so pointer reporting is taken while the
  screen runs (`tui/draw.go`: `MouseModeCellMotion`); a terminal that reports no pointer turns the
  wheel into arrow keys, which belong to the box. Taking the pointer takes the terminal's own
  selection too, so the screen marks and copies text itself (`tui/selection.go`), in transcript rows,
  and lets the marking go whenever the rows are laid out again. Every pointer mode and the keyboard protocols v2
  asks for are still off before it draws and on the way out — the server screen run on its own wears
  the same belt (`tui/scroll.go`, `tui/tui.go`: `writeModesOff`).
- **A letter is never a shortcut where one can be typed.** Every list and the settings narrow as you type, so
  their keys are the ones in `tui/list.go` (`keys`, `readKey`), and `docs/usage.md` names one key per action.
- **Styles are rebuilt only on the screen's goroutine** (`tui/palette.go`: `usePalette`). They are
  package variables read by every drawing, so a theme switch happens in `Update`, never from a run.

## House rules

- **Comments: one line, maximum.** No block of consecutive `//` lines, no paragraph comments: the
  codebase is one-line-only today, keep it that way. Say why, not what, in a single line — if the
  reasoning will not fit, the line is the conclusion and the detail goes in `docs/`, `TODO.md`
  or the commit message. No `/* */` comments.
- One component per file, named after what it holds; tests mirror the source file.
- gofmt-clean (enforced by `make check`), comments wrapped to about 110 columns.
- Unix only: no Windows port, no `_windows.go` files, no build tags. `exec_command` relies on
  `setpgid` and `kill(-pid)`.
- No provider SDK and no new dependency without a reason stated in the commit. HTTP, JSON and SSE
  are the standard library; `charm.land`'s Bubble Tea, Bubbles and Lip Gloss v2 are the screen, `chroma` the code colouring,
  `goldmark` the markdown, `yaml.v3` the settings file.
- User-visible changes get a line under `[Unreleased]` in `CHANGELOG.md` (Keep a Changelog): CD cuts
  the release notes out of that file, so an entry is not optional and a release needs a release-prep
  commit that renames `[Unreleased]` to `[X.Y.Z] - date`.
- MIT licence, in `LICENSE` and nowhere else: no per-file headers, and do not edit the copyright line.

## Tests

`go test ./... -count=1`, 1,000+ tests. Every behaviour change is covered by a test
in the test file of the component it verifies.

- Names read as sentences about the behaviour: `TestTheNullDeviceIsNotATerminal`,
  `TestATurnCannotBeStartedOverOneAlreadyRunning`.
- Never touch the developer's `~/.ykode`: point `$YKODE_HOME` at a scratch directory
  (`t.Setenv`, then `home.Reset()` when the package caches it).
- Servers are `httptest` ones driven by scripted replies; the screen is driven through a fake
  terminal (`tui.run`'s writer argument), and pointer reports are fed as real escape bytes.
- A benchmark in a package is the cost of a screen or a reply, not a micro-benchmark.

## Where a change goes

- **New theme:** one `Palette` in `internal/theme/theme.go`; the setting's choices, the screen and
  `theme_test.go`'s checks all read that list. Leave the change grounds empty when it has a background.
- **New tool:** a file in `internal/tools` implementing the `Tool` interface and `Class()`, added
  in `tools.BuiltIn`, with its class decision left to `agent/class.go`.
- **New slash command:** one row in `agent/commands.go` (name, argument, meaning, waits-or-not),
  handled in `tui/run.go` if it needs a screen, and covered by `agent/commands_test.go` that the
  list and the gate agree.
- **New setting:** one knob in `config/catalogue.go`, its default in `config/presets.go`, and the
  live/not-live column decided there — the settings screens read the table, so they need no edit.
- **New wire field:** `internal/llm/types.go`, and a test that a request the server has never been
  sent is only sent when it has to be: shape changes move every later token.
