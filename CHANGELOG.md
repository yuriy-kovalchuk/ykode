# Changelog

What changed in ykode, newest first, in the [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
shape. The release notes are cut from this file: before tagging `vX.Y.Z`, move the `[Unreleased]`
entries under a new `[X.Y.Z] - YYYY-MM-DD` heading and start `[Unreleased]` again, because `cd.yml`
refuses a tag with no section or an empty one rather than publishing notes nobody wrote.

## [Unreleased]

## [0.1.6] - 2026-12-27

### Added

- **The model can look back past a summary.** After a compaction, `read_earlier` finds earlier messages, results
  and its own thinking in the saved conversation.
- **Commands can get more of your environment.** Name the variables in `tools.pass_env`; `/jobs` gets them too.
- **Thinking is shown from servers that send it as `reasoning`**, not only as `reasoning_content`.

### Changed

- **`write_file` and `edit_file` replace a file in one step**, so a crash or a full disk leaves the old one whole.
- **`--continue last` resumes the conversation used last**, not the one started last.
- **The documentation says plainly that ykode has no guardrails** and does not keep keys from commands.

### Fixed

- **Command output with Windows line endings is no longer lost.**
- **Pictures with a transparent background no longer reach the model all black**; they are laid on white.
- **`edit_file` refuses text that occurs in two overlapping places**, instead of changing the first.
- **A long request can run out of context more than once.** The second time ended it.
- **Parallel tool calls stay apart** on servers that send no index, or the same one, for each.
- **An answer that mentions `<tool_call>` is shown whole**; everything after the tag was hidden.
- **The file tools refuse a named pipe** instead of waiting on it forever.
- **Absolute paths work in a project opened through a symbolic link.**
- **A server that never answers is reported as silent**, not as "context canceled", and raising
  `stream_idle_sec` above 10 minutes now lengthens that wait too.

## [0.1.5] - 2026-12-22

### Added

- **A redesigned screen.** A start screen, a prompt box that shows what it is for and which keys matter, and a
  conversation that marks questions, answers, thinking and tool calls apart. Long prompts show their size in tokens.
- **Conversations can be read without continuing them.** `/sessions` groups them by day and previews where each
  stopped; `tab` opens one whole.
- **Settings are found by typing**, with details beside the list, and themes are previewed as you move over them.
- **Background jobs.** `/jobs start COMMAND` runs a command beside the session, and `/jobs` shows them live with
  their logs. They are yours: the model is not told about them.
- **Skills.** Markdown instructions in `~/.ykode/skills`, loaded into a prompt with `/skill:name`.
- **Scripts.** `-p -` reads the task from stdin, `--input FILE` from a file, and `--json` prints one structured result.
- **Saved conversations can be searched, branched and exported** with `ykode sessions`.
- **API keys.** `/login` saves one, readable only by you and sent only to the server it was saved for.
  `$LOCAL_LLM_API_KEY` works too.
- **`ctrl+enter` sends a message at once**, stopping the reply in progress.
- **Text is copied by dragging over it with the mouse.** Double-click takes a word or path, triple-click a line.
- **One long command can be opened with a click**; `ctrl+r` still opens or folds all of them.
- **`ctrl+end` jumps to the newest output**, also during a run.
- **`/tools` shows what the model is told** about each tool.
- **ykode has an icon.**

### Changed

- **Keys mean the same on every screen.**
  - `ctrl+enter` no longer starts a new line: use `shift+enter` or `ctrl+j`.
  - `ctrl+c` quits on the second press when idle.
  - `delete` resets a setting, instead of `r` or `backspace`.
  - Letters always type in lists and settings, so searching for `login` works.
  - The arrows move in the prompt and never scroll the conversation; `pgup`, `pgdown` and the wheel do.
  - `f1` lists the keys. Most other old keys keep working for one release.
- **A model that is stuck is stopped**: a tool call that repeats the same lines without end, or the same calls with
  the same results 20 times in a row.
- **ykode says when the server lost its cache** and had to read most of the conversation again.
- **Resizing a session full of edits is about three times faster**, and `/sessions` opens at once.
- **The README and documentation are much shorter**, and match what the program does.

### Fixed

- **A tool call written as text keeps its backticks.** They were cut out before the call ran, so files and
  commands lost words.
- **A conversation cut short by a crash can be continued more than once.** The second time was refused.
- **Tool-call arguments go to the server as a string**, as the API defines them; some servers refused the
  conversation after the first call. Arguments that arrive wrapped in a string are understood too.
- **A `-p` run that ends without an answer exits with an error**, not 0.
- **`--continue last` skips conversations it cannot continue**: empty, unreadable or from another project.
- **Runs started at the same moment no longer share a conversation.**
- **Your original request stays protected** when you type during a run and the conversation is shortened.
- **Summaries include the pictures**, and no longer lose the server's cache because of them.
- **`write_file` leaves a file alone when it cannot read the old one.**
- **`read_file` says when it cut a long line.**
- **`exec_command` says when something it started is still running**; it said it was killed.
- **The git state no longer reads "clean" when `git status` failed.**
- **The context window is found on more servers**, through `max_input_tokens`.
- **A server that answers without streaming is asked once**, not twice.
- **Very large pictures are refused before they are decoded.**
- **Code indented with tabs is indented on the screen**, and still copies as tabs.
- **`up` in a wrapped prompt moves up a row** instead of jumping to an earlier prompt.

## [0.1.4] - 2026-12-13

### Fixed

- **A fold no longer keeps a summary cut off at its token cap.** The summary was capped at 1,500 tokens,
  which a long session outgrows: the recap stopped mid-sentence before *Critical context* and *Next
  steps*, was kept anyway, and the run carried on without knowing what came next. A fold now gives the
  summary all the room the window has left (at least 1/32 of it, up to 12,000 tokens, is kept free for
  it), caps the summary's thinking so that room stays for the text, and refuses a summary that stopped
  at `max_tokens`: it is asked again with thinking off, and the turns stay as they are if that is cut too.

## [0.1.3] - 2026-12-06

### Fixed

- **The first-run setup screen is centred.** Run on its own it drew its box against the terminal's
  top-left corner; it now sits in the middle, the way the same box does over a running session.
- **Radiance's models are no longer blind to pictures**: vision detection reads radiance's own
  `capabilities.image` on `/v1/models`, so a loaded vision model stops being refused images with
  "this model reads no pictures". A parked model reports `null` and stays text-only until the first
  request warms it.

## [0.1.2] - 2026-12-05

### Added

- **An ask typed mid-turn can go at once**: `enter` on an empty box stops the reply in flight and sends
  what waits, instead of letting the reply and its tools finish first. A running tool is left to finish.
- **`ctrl+z` suspends the session to the shell**, from any screen, and `fg` brings it back redrawn; the
  terminal is handed back with the keyboard protocols popped, as on the way out.

### Changed

- **A reply that ends after its thinking is asked to carry on, not sent again unchanged.** The same
  request tended to stall the same way every time; the retry now carries a short note asking for the call
  or the answer the thinking settled on. A resumed session shows that note as a notice, not as an ask.
- **A fold no longer asks a template for two things it refuses together.** The summary request carried
  `enable_thinking: false` *and* the session's `reasoning_effort`, and a chat template that reads both
  answers `Conflicting thinking settings` with a 500 — so the fold could not run at all on a server whose
  template checks. The switch now travels only when thinking is off, as it does on every other request;
  the first ask keeps the session's own effort word so the prompt cache still covers the prefix, and the
  second ask, after a summary that came back empty, turns thinking off outright.
- **A resumed conversation folds again.** Once the recap a fold wrote had been trimmed away, a resume
  could read back a conversation beginning with a tool call, and the fold refused every one of them —
  automatic and `/compact` alike — saying "too little older work to fold" for the rest of the session.
  The refusal looked at the conversation's first message instead of at whether anything older was left
  to fold, which is what the fold itself checks.
- **Thinking runs deeper by default, and no ask has a round-trip limit.** `thinking_level` starts at
  `high` instead of `medium`, and `max_turns` starts at 0 — no limit — instead of 100. An ask now runs
  until the model answers; set `max_turns` to a count when you want a runaway stopped.
- **A stream line is no longer capped below the answer it belongs to.** One `data:` line could hold at most
  1 MiB while a whole response was allowed 8, so a server writing one large tool result on a single line was
  refused. Both are now the same ceiling, and the refusal names it.
- **`/compact` folds whatever is older than the newest call, whatever its size.** The automatic fold keeps
  its rules — the newest two call blocks and a fifth of the window — because it costs a request and has
  to be worth it. A fold you ask for has no such floor: a conversation of one call folds too, and one
  smaller than the room the automatic fold keeps folds instead of saying there is too little to fold.
- **`/compact` takes words that say what the summary must keep.** `/compact keep the test names and the
  two commands` folds as before and puts that line under the sections the summary is written in, so a fold
  you care about can be aimed instead of hoping the model guessed. A bare `/compact` asks exactly what it
  asked before, so the prefix it shares with the turns stays cacheable.
- **A long summary is no longer cut at 6,000 characters.** The recap is the only memory of the folded
  turns, and the cut landed wherever the 6,000th character fell — which in practice took the end of
  `## Next steps`, the one section the next ask acts on. The summary now ends where the model ends it,
  inside the room the request was given.
- **An open plan the model stops updating is named back to it.** After six rounds of calls with no plan
  call while a step is still open, the newest result ends with a line naming the step the plan is on and
  asking for it to be marked as it finishes; the plan tool's description asks for the same. Models tended
  to write the plan once and mark every step done only in the closing summary.

### Removed

- **The instruction files are no longer cut to fit the window.** `AGENTS.md` and `CLAUDE.md` go into the
  prompt whole. The cap that gave them an eighth of the window truncated the project's own rules
  silently: the cut landed wherever the last line break fell, which could throw away far more than the
  cap allowed, and at a 16k window it took the tail of the repo's file while the operator's stayed
  intact. A window too small for the rules now fails at the ask with the token count and the window it
  was measured against, which names `/compact` and `--ctx`.
- **Nothing asks before a tool runs.** The confirmation prompts, the `always` memory behind them and
  the `assume_yes` and `permissions.allow` settings are gone: `exec_command` reaches the same disk by
  another road, so the prompts were friction rather than a boundary. A file tool still refuses a path
  outside `--root` and says so, and `ask_user` still asks — that one is the model's question, not a
  permission. **A settings file that sets `assume_yes` or `permissions.allow` is now refused by name.**

### Fixed

- **An edit that matched only by ignoring whitespace takes the file's indentation.** It used to keep the
  file's own indentation in front of the model's, so a block written with spaces in a tab-indented file
  came out indented twice.
- **An ask typed while `/compact` wrote its summary starts when the summary is in.** It used to wait
  under the prompt until another ask was sent, and then reach the model after it.
- **`edit_file` names the edits that overlap by the numbers it was given.** It reported their places
  in the file instead, so a batch whose overlapping pair was not last in the file was told to merge
  two edits that did not overlap, and the model went round in circles.
- **The prompt box carries no placeholder.** It said `Hello hello`, which shipped in 0.1.1 and is not
  a thing to say to anyone.
- **A server that puts a whole message on one stream line is refused by name.** The failure read
  `bufio.Scanner: token too long`; it now says the data line was over the size ykode reads.

## [0.1.1] - 2026-11-28

### Changed

- **The thinking level sets the depth, and the cap is its own setting.** A level now reaches the server
  as `reasoning_effort` (`off` as `none`, still with `enable_thinking: false`), where before it only set a
  token budget and the depth stayed at the server's default. The token cap is the new `thinking_budget`
  (`--thinking-budget`), sent as `reasoning_budget_tokens` and `thinking_budget_tokens`; unset, thinking
  gets what the reply can spare after 1,024 tokens for the answer, where `medium` used to cap it at 8,192.
  A word a model's template refuses is asked again with the nearest one it takes.
- **The context window is read from more servers**: a model list that gives it as `-c N`,
  `--ctx-size=N`, `context_length`, `max_context_length` or `max_model_len` now sets the window, so the
  footer's fullness bar and the folding budget work on routers that list several models.
- **Leaving prints the resume command alone on its last line**, so the whole line can be copied; a project
  path that needs quoting gets single quotes, which keep a `$` or a backtick literal.

### Removed

- **`/settings KEY VALUE`**: a setting is changed on the screen a bare `/settings` opens, which applies it
  to the running session where it can. `/settings list` and `/settings KEY` still print the knobs.

### Fixed

- **A paste goes where the screen shows it**: with a settings, server or list screen open, a paste no longer
  lands in the hidden prompt box; it types into the value, URL or filter being edited instead.
- **The thinking cap does not promise a cap while thinking is off**: the `thinking_budget` row says no cap
  is sent, rather than naming one the request never carries.
- **A server error quoted in full stays readable**: the quote is cut on a whole character, so it can no
  longer end in a broken one.

### Added

- **`ctrl+r` shows commands whole**: a command cut to its row is shown in full under it, line breaks
  kept, until `ctrl+r` folds them back.
- **Code in thinking keeps its shape**: a fenced block the model writes while thinking is drawn line for
  line, indented and with its language named, instead of being run into the prose around it. It stays
  in thinking's colours: coloured code belongs to the answer.
- **A long paste is one token in the box**: past 10 lines or 1,000 bytes a paste becomes
  `[Pasted text #1 +42 lines]`, so the box stays quick; the model receives the whole text.

## [0.1.0] - 2026-11-21

The first release of ykode, an experimental terminal coding agent for local inference engines,
written in Go as a learning project.

### Added

- **The agent loop** over one streaming path: `/v1/chat/completions` with tool calls over SSE, against
  `llama-server` or another OpenAI-compatible local server. No provider SDK, no API key, no telemetry.
- **Six tools**: `read_file`, `write_file`, `edit_file`, `exec_command`, `plan` and `ask_user`. File
  access is confined to the project root, and writes and commands are confirmed unless allowed.
- **A full-screen terminal UI** with themes, code colouring and markdown, plus `-p TASK` for one task
  with no screen.
- **Context management for small windows**: budgets measured against the server's window, tool output
  cut to fit, older turns folded into a summary (`/compact`), and byte-stable requests so the server's
  prompt cache keeps hitting.
- **Saved conversations** that resume exactly as they were sent (`--continue`, `/sessions`).
- **Settings** in a global and a per-project file, edited from the `/settings` screen.
- **Pictures** for vision models: `read_file` on an image, `@path` in an ask, and `ctrl+v` from the
  clipboard.
- **llama.cpp extras**: the window read from `/props`, prompt reading progress, and the server's cache
  saved and restored across runs (`save_server_cache`).
- **One static binary** for Linux (amd64, arm64) and macOS (arm64), with `SHA256SUMS` and cosign
  signatures on every release.

[Unreleased]: https://github.com/yuriy-kovalchuk/ykode/compare/v0.1.4...HEAD
[0.1.4]: https://github.com/yuriy-kovalchuk/ykode/releases/tag/v0.1.4
[0.1.3]: https://github.com/yuriy-kovalchuk/ykode/releases/tag/v0.1.3
[0.1.2]: https://github.com/yuriy-kovalchuk/ykode/releases/tag/v0.1.2
[0.1.1]: https://github.com/yuriy-kovalchuk/ykode/releases/tag/v0.1.1
[0.1.0]: https://github.com/yuriy-kovalchuk/ykode/releases/tag/v0.1.0
