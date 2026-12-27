# Using ykode

Type a request and press `enter`. The model thinks, calls [tools](tools.md), reads the results and goes on
until it answers. `esc` stops it.

## Commands

| command | what it does |
|---|---|
| `/help` | list the commands |
| `/settings [list \| key]` | change [settings](settings.md); `list` prints them all, a key explains one |
| `/model [id]` | list the server's models, or switch |
| `/think [level]` | set how deeply the model thinks |
| `/sessions` | read or continue a saved conversation |
| `/compact [what to keep]` | replace the older part of the conversation with a summary |
| `/reset` | forget the conversation, after asking |
| `/ctx` | show how full the context window is |
| `/usage` | show the tokens used |
| `/plan` | show the model's checklist |
| `/tools` | show the tools and what the model is told about them |
| `/jobs` | show [background jobs](#background-jobs) |
| `/skills`, `/skill:name` | list [skills](skills.md), or load one |
| `/login` | save an [API key](settings.md#api-key) |
| `/create-local-setting` | create a settings file for this project |
| `/exit`, `/quit` | quit |

Commands that change the conversation or the model wait until the model has finished.

## Keys

| key | what it does |
|---|---|
| `enter` | send; while the model works, the message waits for its next step |
| `ctrl+enter` | send now, stopping the reply in progress; a running tool finishes first |
| `shift+enter`, `ctrl+j` | new line |
| `tab` | complete a command |
| `ctrl+v` | paste text, or a picture |
| `up`, `down` | move in the prompt, then through earlier ones |
| `pgup`, `pgdown`, mouse wheel | scroll the conversation |
| `ctrl+end` | jump back to the newest output |
| `ctrl+r` | show long commands and errors in full; click one marked `▸` to open only that |
| `ctrl+o` | fold the checklist |
| `esc` | stop the model, or go back |
| `ctrl+c` | stop the model; twice when idle, quit |
| `ctrl+z` | suspend; `fg` returns |
| `f1` | list the keys |

Not every terminal can send `ctrl+enter` or `shift+enter`. Use `enter` twice to send now, and `ctrl+j` for a
new line.

The prompt also takes the usual shell keys: `ctrl+a`, `ctrl+e`, `ctrl+u`, `ctrl+k`, `ctrl+w`. A long paste
shows as one block, such as `[Pasted text #1 +42 lines]`; the model gets all of it.

**Copying:** drag with the mouse to copy. Double-click takes a word or path, triple-click a line. Hold `shift`
to use your terminal's own selection.

## Lists

`/sessions`, `/jobs`, `/model`, `/tools`, `/help` and `/settings` share the same keys:

| key | what it does |
|---|---|
| type | filter the list |
| `up`, `down`, `pgup`, `pgdown`, `home`, `end` | move |
| `enter` | choose |
| `tab` | read the whole entry, in `/sessions`, `/jobs` and `/tools`; `left` and `right` go to the next one |
| `delete` | reset a setting, or stop a job |
| `esc` | go back |

## Conversations

Conversations are saved in `~/.ykode/sessions` for 30 days. When you quit, ykode prints the command that
resumes this one. A conversation can only be continued in its own project.

```sh
ykode --continue last                               # the one used last in this project
ykode sessions search "retry"                       # find text in all of them
ykode sessions branch SESSION_ID INDEX              # copy the first INDEX messages into a new one
ykode sessions export [--output FILE] [SESSION_ID]  # write one, or all, as JSON
```

`search` prints the session, message number, role and a snippet, separated by tabs. Message numbers start
at 0, and `branch` stops before `INDEX`. `search` and `branch` take `--json`.

When the context window fills up, ykode asks the model to summarise the older part of the conversation, and
drops the oldest tool results if that is not enough. It tells you when it does either.
The model can still look up what was replaced, its own thinking included, with the `read_earlier` tool. That
needs a saved conversation, and a branch does not take the replaced part with it.

## When the model gets stuck

- A reply that keeps repeating the same lines is stopped.
- A run that makes the same calls with the same results 20 times in a row is stopped.
- A reply that ends after thinking, with no answer, is asked to carry on, twice at most.
- `max_turns` sets a limit on the replies one request may take. By default there is none.

## Background jobs

```text
/jobs start npm run dev
/jobs logs j1
/jobs cancel j1
```

`/jobs` alone opens a live list with each job's status and output. Jobs are yours: the model is not told
about them and cannot use `/jobs`. They run in the project with the same environment as the model's commands, and stop when
ykode exits. Avoid jobs that change files the model is editing.

## Scripts

```sh
ykode -p "what does main.go do?"
git diff | ykode -p -                 # the task comes from stdin
ykode --input task.txt --json
```

Plain `-p` prints a short header, then the answer. For a script use `--json`, which prints only the result;
everything else goes to stderr. A run that ends without an answer
exits with an error. A task may be up to 16 MB.

The token counts are added up over the run:

```json
{
  "answer": "main.go contains the entry point.",
  "session_id": "s20261222-101010.000",
  "model": "my-model",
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

`finish_reason` is left out if the server gives none.
