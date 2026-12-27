# Settings

`/settings` changes everything here. Type to find a setting, `enter` edits it, and `delete` puts it back to
its default. Each entry shows its current value, where that came from, and whether a change applies now or at
the next start.

ykode keeps its files in `~/.ykode`, or in `$YKODE_HOME` if you set it.

## Where a value comes from

Each source overrides the ones before it:

1. the defaults
2. `~/.ykode/settings.yaml`
3. `.ykode/settings.yaml` in the project, which `/create-local-setting` creates
4. `$LOCAL_LLM_URL` and `$LOCAL_LLM_MODEL`
5. flags

An unknown key stops ykode at startup and is named, so a typo is never ignored.

**Project settings need your trust.** A project's file could point ykode at another server, so ykode asks
before it applies `base_url`, `model`, `keep_sessions`, `tools.command_log_dir`, `tools.keep_command_logs` or
`tools.pass_env` from one. It asks again when the file changes. With nobody to ask, as in a script, they are left out.

## All settings

| setting | default | what it does |
|---|---|---|
| `base_url` | `http://127.0.0.1:8080/v1` | the server |
| `model` | the first one listed | the model |
| `thinking_level` | `high` | how deeply the model thinks: `off`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max` |
| `thinking_budget` | no cap | the most tokens thinking may take |
| `max_tokens` | no cap | the most tokens one reply may take |
| `max_turns` | no cap | the most model replies one request may take |
| `context.safety_margin` | `4096` | tokens kept free for the reply, a quarter of the window at most |
| `stream_idle_sec` | `120` | seconds of silence before a reply counts as dead; raise it if long prompts time out. The first word gets 10 minutes, or this if longer |
| `save_server_cache` | `false` | keep the server's cache between runs; see [below](#keeping-the-servers-cache) |
| `tools.disabled` | none | tools the model is not offered |
| `tools.pass_env` | none | your environment variables that commands also get; see [below](#variables-for-commands) |
| `tools.read_lines` | `2000` | lines `read_file` returns by default |
| `tools.exec_timeout_sec` | `60` | seconds a command may run by default |
| `tools.keep_command_logs` | `24h` | how long command output is kept |
| `tools.command_log_dir` | `~/.ykode/logs` | where it is kept |
| `keep_sessions` | `720h` | how long conversations are kept |
| `theme` | `auto` | the colours; see [themes](#themes) |

Sampling is set per model, in the file only. A value you leave out is the server's choice:

```yaml
models:
  my-model:
    thinking: { temperature: 0.6, top_p: 0.95 }
    no_think: { temperature: 0.7, top_k: 20 }
```

The other fields are `min_p` and `presence_penalty`.

## Flags

| flag | what it does |
|---|---|
| `--root DIR` | the project folder; the default is the current one |
| `--base-url`, `--model`, `--max-turns`, `--max-tokens`, `--thinking`, `--thinking-budget` | the setting of that name, for this run |
| `--no-think` | same as `--thinking off` |
| `--ctx N` | the context window, when the server reports none or the wrong one |
| `--continue ID` | resume a conversation: `last`, or enough of its id |
| `-p TASK`, `--input FILE`, `--json` | run one task without the screen; see [Scripts](usage.md#scripts) |
| `--version` | print the version |

## API key

`/login` saves a key for the current server, and so does the key field on the first-run and server screens.
It is stored in `~/.ykode/auth.json`, readable only by you, and never in the project. Without a saved key,
ykode uses `$LOCAL_LLM_API_KEY`.

A key is sent only to the server it was saved for. One saved by an older version goes to any server until
you switch servers.

ykode never prints the key, but does not keep it from commands the model runs: they can read that file and
ykode's own environment. Use a key with few rights.

## Variables for commands

Commands and `/jobs` get `PATH`, `HOME`, `TERM` and `LANG`. To pass on more, name them; the values come from
the environment you start ykode in:

```yaml
tools:
  pass_env: [GOPATH, JAVA_HOME, SSH_AUTH_SOCK]
```

A project's list is added to yours.

## Project instructions

ykode gives the model `~/.ykode/AGENTS.md`, then the project's `AGENTS.md` and `CLAUDE.md`, whichever exist.
They are read at startup and count towards the context window.

## Thinking

`thinking_level` sets how deeply the model thinks, `thinking_budget` how long. Models accept different
levels: if yours refuses one, ykode uses the nearest it takes and says so. Thinking counts towards the reply,
so 1,024 tokens are always kept for the answer, or half the reply if it is shorter than that.

## Keeping the server's cache

Servers usually keep the last conversation in memory, so each request reads only what is new. After a
restart, `--continue` has to read everything again, which can take minutes.

`save_server_cache` avoids that on llama.cpp, the only server it works with. Start the server with
`--slot-save-path DIR` and a single slot. A long conversation can take gigabytes on disk.

## Themes

- `auto` picks a light or dark palette from your terminal's background; `ykode-dark` and `ykode-light` force one.
- `terminal` uses only your terminal's own 16 colours.
- `dracula`, `nord`, `solarized-dark`, `solarized-light`, `gruvbox-dark`, `gruvbox-light`,
  `catppuccin-mocha`, `catppuccin-latte`, `tokyo-night`, `one-dark` and `monokai` also change the terminal's
  background until you quit.

Themes are previewed as you move over them in `/settings`.
