# Changelog

What changed in ykode, newest first, in the [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
shape. The release notes are cut from this file: before tagging `vX.Y.Z`, move the `[Unreleased]`
entries under a new `[X.Y.Z] - YYYY-MM-DD` heading and start `[Unreleased]` again, because `cd.yml`
refuses a tag with no section or an empty one rather than publishing notes nobody wrote.

## [Unreleased]

### Added

- **Background jobs can be managed with `/jobs`.** `/jobs start COMMAND` runs a long shell command
  without blocking the prompt; `/jobs` lists status, `/jobs logs ID` reads its log, and `/jobs cancel ID`
  cancels its process group. Jobs are user-controlled, never added to the model conversation, and are
  cancelled when ykode exits.
- **A saved conversation can be read without continuing it.** `/sessions` groups them by day and shows where
  each one stopped; `tab` opens one whole, drawn as the session would draw it.
- **`/jobs` opens a live screen**: what runs, for how long, how it ended and what it printed. `tab` follows a
  log, `delete` stops a job, and the footer counts the ones still running.
- **`ctrl+enter` sends an ask at once**, stopping the reply in flight; before it took `enter` twice.
- **One long command can be expanded with a click.** A row that was cut now says so with `▸ ctrl+r`; the key
  still expands or folds all of them, and now shows the rest of a failure too.
- **Settings are found by typing**, and themes are drawn as the cursor passes over them.
- **`/tools` reads what the model is told** about each tool, its arguments included.
- **The prompt box shows what it is for.** Its colour and name follow what is happening — an ask, a command, a
  question to answer, the model at work — and its lower edge names the keys that matter there. A light runs
  along the edge while the model works; commands, pictures and held pastes are coloured as you type; and a long
  prompt says its lines and about how many tokens it costs, pastes counted whole.
- **The conversation is easier to scan.** An ask has the prompt box's fading frame, an answer a `◆` in its margin and
  coloured headings and bullets, thinking its name above it, a tool call a rail coloured by how it went, and a
  finished turn a rule across the session. A copy leaves all of that out.
- **ykode has an icon**, in `assets/`, and an empty session opens with the same `yk` letters.
- **An empty session opens on a start screen**: the model, its window, the project and what to try first.
- **Global Markdown skills can be loaded on demand.** Skills live only in `$YKODE_HOME/skills`;
  `/skills` lists them, `/skill` or `/skill:` autocompletes their names, and `/skill:name [arguments]`
  loads one into the current prompt without changing the system prompt or adding project-local skill
  storage.
- **LiteLLM API keys can be entered in the UI.** `/login` and the optional field on the server setup
  screen use a masked prompt and save explicitly entered keys in the user-level `$YKODE_HOME/auth.json`
  with `0600` permissions, never in the project's `.ykode` folder. A stored key takes precedence over
  the `$LOCAL_LLM_API_KEY` environment fallback.
- **Saved conversations can be searched, branched and exported.** `ykode sessions search` finds text
  across saved conversations; `branch` copies an exclusive message prefix into a new resumable session
  without changing its source or project root; `export` writes one conversation or all non-empty
  conversations as JSON, to stdout or a `0600` output file.
- **One-shot tasks accept stdin and files, with structured JSON output.** `-p -` reads a task from
  stdin, `--input FILE` reads it from a file, and `--json` writes one result object to stdout while
  diagnostics stay on stderr.
- **`ctrl+end` jumps to the live end while reading older chat.** It works during a run and with text
  in the prompt, and subsequent output follows the reader again. At the live end it keeps the input's
  usual `ctrl+end` editing behavior.
- **Text in the transcript can be marked with the mouse and is copied on release.** Drag to mark, double
  click for a word (a path or URL whole), triple click for the row; holding the drag above or below the
  transcript scrolls it. The marking is drawn reversed in every theme, and the copy leaves out the
  prompt's card, the gutters and the session's margin while a code block keeps its tabs. It goes to the
  system clipboard (`wl-copy`, `xclip`, `pbcopy`) and through the terminal by OSC 52, which reaches the
  local clipboard over ssh; the footer says which took it. A click or `esc` lets the marking go.

### Changed

- **Every key does one thing on every screen.** Lists and settings now take every letter as typing: `j`, `k`,
  `g` and `G` moved the cursor, so a search for `login` looked for `loin`. `delete` resets a setting, where `r`
  and `backspace` did; page keys move by a page everywhere; `ctrl+c` quits an idle prompt on the second press;
  `ctrl+enter` no longer starts a new line (`shift+enter` or `ctrl+j` does); and `ctrl+u` and `ctrl+d` edit a
  prompt being written. `f1` lists the keys, on any keyboard layout. The other old keys still answer for one release.
- **The screens use the terminal they have**: the details stand beside the list where there is room, in one
  frame with the keys in its edge, a scroll bar and a highlighted row.

- **A saved API key belongs to its server.** `/login` and the server screen keep a key per server, and one
  is never sent to another: a new address is tried without it, and the screen says so. A key saved by an earlier
  version still goes to any server until you switch servers, which ties it to the one you were using.
- **A call that repeats the same lines without end is stopped**, and so is a run that makes the same call with
  the same result 20 times in a row.
- **ykode says when a server lost its cache**: once per run, when most of a prompt that only grew was read again.
- **`/sessions` opens at once** and fills in when the conversations are read, and resizing a session full of
  edits redraws about three times faster.

- **JSON one-shot startup banners and diagnostics use stderr.** Structured output remains the only
  task object on stdout, so piping or redirecting a JSON run no longer captures banners; plain
  one-shot output keeps its existing behavior.
- **The arrow keys no longer scroll the transcript, and scrolling no longer depends on the box.** The arrows
  belonged to the transcript only while the prompt held one line, so a multi-line ask took the scroll keys
  away — and at the box's first or last line they did nothing at all. Now the arrows are always the caret's:
  past the box's top row `up` takes the caret to the ask's start and then walks the earlier prompts, `down`
  mirrors it, and the transcript scrolls on `pgup`/`pgdown`, `ctrl+u`/`ctrl+d`, the wheel and `end`
  whatever the box holds.
- **The mouse wheel scrolls the session again, and never the prompt box.** The screen did not report the
  pointer, so a terminal turned the wheel into arrow keys — which the box then ate, scrolling the prompt
  instead of the conversation. The screen now takes pointer reporting while it runs, so the wheel arrives
  as its own event and scrolls the transcript.

### Fixed

- **A tool call written as text keeps its backticks.** `` `go build` `` inside such a call was cut out before
  the call ran, so files and commands lost words; only a call that is itself quoted is an example now.
- **A conversation whose last line was cut short can be continued more than once.** The next line was glued
  to the broken one, and the following resume refused the file. `sessions search` and an export of everything
  now pass over a damaged conversation and name it on stderr instead of failing.
- **Tool-call arguments go to the server as a string**, as the API defines them; servers such as vLLM refused
  the object ykode sent once a conversation held a call.
- **`-p` and `--json` runs that end without an answer exit with an error**: cancelled, stopped for repeating
  itself, or no text. They exited 0.
- **`--continue last` picks the newest conversation this project can go on with**, passing over empty ones
  (`/reset` leaves one), other projects' and ones it cannot read. A log from a newer ykode is refused even
  when it names no project, and so is a line that is not a message.
- **Runs started at the same moment get their own conversation.** Two could share an id and mix their logs.
- **An ask typed mid-run no longer takes the original ask's protection** when the conversation is folded or cut.
- **A fold sends the pictures too**, so the summary sees them and the server's cache still matches.
- **`read_file` says when it cut a long line**, and stops suggesting a larger limit at the maximum.
- **The git state no longer reads "clean" when `git status` failed**, and a repository with no commit is one.
- **`exec_command` says a leftover background process is still running**; it said it was killed.
- **A server that answers with plain JSON instead of a stream is asked once**, not twice.
- **`tab` on a full skill name adds the space for its arguments**, and a linked `SKILL.md` is skipped with a
  warning instead of hiding every skill below it.
- **`finish_reason` in `--json` is the last turn's own**, not one left from an earlier turn.
- **`make eval` uses the stored API key**, and refuses flags it would ignore, such as `--json` and `-p`.
- **An export replaces a link at its destination** instead of writing through it, and a task read from a file
  or stdin is limited to 16 MB.

- **The context maximum now comes from `max_input_tokens`.** Routers can list several models and annotate
  only the loaded one; ignoring that field left startup and `--continue` showing just the current count.
  The footer now shows `ctx used/max` when the server supplies the input window.
- **`write_file` preserves a file whose old contents cannot be read.** Only a missing file is treated
  as new; any other read error stops the write instead of replacing the original.
- **String-wrapped tool arguments run after normalization.** Servers that nest a JSON object in a
  string now reach the tool as an object, while malformed arguments still produce the parse error.
- **Pictures are capped before decoding and measured as they travel.** Headers over 16 megapixels are
  refused, and PNG/JPEG selection compares the base64 payloads actually sent against the 4 MiB cap.
- **Cancelling the TUI run context stops the screen.** Bubble Tea now receives that context, so its
  normal terminal cleanup runs on cancellation.
- **Tab-indented code is indented on the screen.** The screen drops a tab character, so a Go or Makefile
  block in an answer was drawn flush left; a tab is now drawn with four columns of room and still copies
  back as a tab.
- **`up` on the second row of a wrapped prompt moves the caret up a row** instead of leaving the prompt for
  an earlier one.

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
