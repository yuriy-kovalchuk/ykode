# Commands and keys

## How a turn runs

A model answers, asks for tools, the loop runs again, and its thinking is shown apart from its answer.
A reply that ends after its thinking, with no call and no answer, is not kept: the same request is sent
again, at most twice per stall, because a kept one teaches the model that a turn may end there.
Requests stay byte-stable: the system prompt and the tool list never change mid-session, and news
about the date or the git state travels on the newest ask, so the server's prompt cache keeps hitting.

## Noninteractive tasks

`-p TASK` answers one task without opening the screen. `-p -` reads the task from stdin until EOF,
preserving its newlines; `--input FILE` reads it from a file instead. These input forms cannot be
combined with another `-p`, and empty or whitespace-only input from either form is rejected. They
disable the screen and never consume stdin for a project-trust question.

`--json` requires one of those task forms (`-p TASK`, `-p -`, or `--input FILE`). It also disables
the screen. After a successful run, stdout contains exactly one JSON object; startup banners,
notices, tool failures, and other diagnostics go to stderr. A failed run still exits nonzero and
reports on stderr. For example:

```sh
printf 'what does main.go do?\n' | ykode -p - --json
ykode --input task.txt --json
```

The result has this shape (the usage counts are summed over the model round-trips):

```json
{
  "answer": "main.go contains the entry point.",
  "session_id": "s20261222-101010.000",
  "model": "qwen",
  "root": "/home/me/project",
  "usage": {
    "turns": 1,
    "prompt_tokens": 120,
    "cached_tokens": 20,
    "output_tokens": 8,
    "finish_reason": "stop"
  }
}
```

A run that ends without an answer (cancelled, stopped for repeating itself, or no text) writes no result
and exits with an error; so does plain `-p`. A task read from a file or stdin may be up to 16 MB.

`finish_reason` is the last turn's, and is omitted when the server does not provide one. Without `--json`, the existing
one-shot answer and banner behavior is unchanged; use `--json` when stdout must contain only the
structured result.

## Saved conversations

The `sessions` subcommands are independent of the model server and operate on every conversation in
`$YKODE_HOME/sessions`, newest first. They use the reconstructed conversation, so folds, revisions,
removals, and other appended changes are reflected rather than exposing raw JSONL records.

```text
ykode sessions search [--json] QUERY
ykode sessions branch [--json] SESSION_ID INDEX
ykode sessions export [--output FILE] [SESSION_ID]
```

`search` performs a case-insensitive substring match over message content, reasoning, tool names,
and tool arguments; system messages are skipped. Its text output is tab-separated `SESSION_ID`,
zero-based `MESSAGE`, `ROLE`, and a short snippet. Indexes still refer to the full reconstructed
slice, so they can be used directly by `branch`. With `--json`, it writes an array of objects with
`session_id`, optional `root`, `message`, `role`, and `text` fields. No matches produce
`no matches` in text mode or `[]` in JSON mode. A conversation that cannot be read is named on stderr and
passed over, here and in an export of everything.

`branch` keeps `messages[:INDEX]`: `INDEX` is zero-based and exclusive, so `0` keeps no messages and
the reconstructed message count keeps the whole conversation. It creates a fresh, collision-free
session ID, leaves the source untouched, and preserves the source project root. Its JSON result has
`session_id`, `source_session_id`, optional `root`, and `index`. Resume the branch with the original
root:

```sh
ykode --continue NEW_SESSION_ID --root /original/project
```

`export` writes one conversation when `SESSION_ID` is given, or an array of all non-empty
conversations when it is omitted. Messages use the normal chat JSON fields (`role`, `content`,
`tool_calls`, and so on). Output goes to stdout, or to `--output FILE` (`--output -` also means
stdout); file exports are created or tightened to `0600`. Export refuses to overwrite a saved
session log, including through a symlink to one; any other symlink at `FILE` is replaced, not followed.

`--continue last` takes the newest conversation of this project that holds something to go on with. An empty
one, such as a `branch` at `0` or what `/reset` leaves, is passed over and is not in `/sessions`, but
`--continue` with its id still opens it.

## Commands

| command | what it does |
|---|---|
| `/help` | the commands, narrowed by typing |
| `/usage` | what the conversation has cost the server |
| `/ctx` | how full the window is, and what the server is caching |
| `/compact` | fold everything older than the newest call into a summary the model writes, whatever its size; words after it say what the summary must keep, and go under the sections it is written in. The fold the run does by itself is more careful: it keeps the newest two calls and a fifth of the window, and only when the conversation is out of room |
| `/sessions` | the conversations saved for this project; pick one and this run continues it |
| `/model [id]` | list this server's models, or switch to one |
| `/think [level]` | how deeply the model thinks, sent as `reasoning_effort`; the token cap is `thinking_budget` |
| `/plan` | the checklist as the model last wrote it |
| `/tools` | what the model may call, and what each description costs |
| `/jobs [start COMMAND \| logs ID \| cancel ID]` | run and inspect long-running shell commands without adding them to the model conversation |
| `/skills` | list the global Markdown skills without loading their bodies; see [Skills](skills.md) |
| `/skill:name [arguments]` | load one global skill into this prompt; `/skill` or `/skill:` offers tab completion; see [Skills](skills.md) |
| `/settings [list \| key]` | the settings screen, where every knob is changed; `list` prints every one, a key explains it |
| `/login` | enter a masked LiteLLM API key; saves it in the user-level `$YKODE_HOME/auth.json`, never in the project |
| `/create-local-setting` | make `.ykode/settings.yaml` for this project |
| `/reset` | forget the conversation; the screen asks first |
| `/exit`, `/quit` | quit |

Leaving a session that saved anything ends with the command that resumes it, alone on the last line,
so the whole line can be copied: `ykode --continue s20261127-101010 --root /path/to/project`.

### Background jobs

In the interactive screen, `/jobs start COMMAND` starts a shell command in the project root and returns
its job id immediately. `/jobs` lists ids, commands and states; `/jobs logs ID` shows the job state, log
path and a cleaned log preview; `/jobs cancel ID` cancels its process group. Logs are capped at the last
64 KiB in that preview, while the full log remains on disk.

Jobs are user-controlled only: the model is not offered a jobs tool, and its prompt and tool list do not
change. Job output is not appended to the conversation or session log. Commands use the same scrubbed
environment and process-group cancellation as `exec_command`; running jobs are cancelled when ykode
exits. A command that leaves children holding its output is marked failed and its process group is
killed after the existing wait delay. Logs live under `tools.command_log_dir` and are cleaned according
to `tools.keep_command_logs`.

A job is still an arbitrary shell command with your permissions, not a sandbox. Foreground tool calls
remain serial, but a running job can overlap later work; do not use one for concurrent project edits.

## Keys

| key | what it does |
|---|---|
| `enter` | send. While a turn runs, what you send waits under the prompt and joins at the next round-trip, after the reply and its tools; `enter` again on an empty box sends it now, stopping the reply in flight (its half is dropped, and the server's prompt cache keeps the resend cheap). A tool that is running is not stopped: the ask goes as soon as it finishes |
| `ctrl+j`, `alt+enter` | start a new line, in every terminal. `ctrl+enter` and `shift+enter` too where the terminal speaks the kitty keyboard protocol or xterm's modifyOtherKeys (kitty, Ghostty, WezTerm, foot, iTerm2, recent xterm); elsewhere they arrive as a plain `enter` and send |
| `ctrl+p`, `ctrl+n` | walk earlier prompts, so a wrong ask is edited rather than repeated; `up` and `down` do the same on an empty box |
| `tab` | complete a command |
| `ctrl+v` | paste the clipboard's picture as an `@path`, or its text |
| a paste | goes in as typed when the box can show it; past 10 lines or 1,000 bytes it is one token, `[Pasted text #1 +42 lines]`, which the model receives as the whole text while the box and the ask's card keep the token. Delete the token to drop the paste; `ctrl+p` sends an old one again |
| `esc`, `ctrl+c` | stop a run; at an idle prompt `ctrl+c` quits |
| `up`, `down` | the caret in the prompt, moving it through the rows of a multi-line or wrapped ask. Past the box's top row `up` takes the caret to the ask's start, and from there, or from an empty or recalled box, walks the earlier prompts as `ctrl+p` does; `down` mirrors it. They never scroll the transcript, so scrolling cannot be taken away by what the box holds |
| `pgup`, `pgdown`, `ctrl+u`, `ctrl+d` | scroll the transcript, by a page or half a page; the mouse wheel scrolls it too, wherever the pointer is and whatever the box holds |
| mouse drag | mark text in the transcript and copy it on release; a double click takes a word (a path or URL whole), a triple click the row. Holding the drag above or below the transcript scrolls it. The copy leaves out the prompt's card, gutters and the session's margin, keeps a code block's tabs, and goes to the system clipboard (`wl-copy`, `xclip` or `pbcopy`) and through the terminal (OSC 52, which reaches over ssh); the footer says which took it. A click or `esc` lets the marking go. Your terminal's own shift-drag still selects as the terminal would |
| `end` | return to the live end when the prompt is empty |
| `ctrl+end` | jump to the live end while scrolled back, including during a run and with text in the prompt; at the live end it keeps the input's usual end-of-input behavior |
| `ctrl+o` | fold the plan |
| `ctrl+r` | show every command whole under the row that cut it, line breaks kept; again to fold them back |
| `ctrl+z` | suspend to the shell, from any screen; `fg` brings the session back as it was. A run keeps its place but a reply in flight is likely lost if the suspension outlasts `stream_idle_sec`, and a command the model started keeps running meanwhile |
| `?`, `ctrl+/` | list the keys |
