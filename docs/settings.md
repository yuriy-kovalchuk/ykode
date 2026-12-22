# Settings

Precedence, lowest first: built-in defaults, `~/.ykode/settings.yaml`, the project's
`.ykode/settings.yaml` (`/create-local-setting` makes one, and it then wins for that project), the
variables `$LOCAL_LLM_URL` and `$LOCAL_LLM_MODEL`, then flags. A settings key nothing reads is refused
by name and line at startup, so a typo fails loudly instead of being ignored. Everything ykode keeps
lives under `$YKODE_HOME`, default `~/.ykode`.

## LiteLLM API key

`/login` opens a masked prompt for a LiteLLM bearer key. ykode saves it in `$YKODE_HOME/auth.json`
with `0600` permissions, preserving other providers' entries. It never writes the key to the project's
`.ykode` folder or `settings.yaml`; a credential path inside that project folder is refused. The
first-run and server settings screens also have an optional masked key field; `tab` switches between
the server URL and that field. Only a key explicitly entered there is saved; an existing key is used
for the server probe without being copied into the file.

A key belongs to the server it was saved for (scheme, host and port), and ykode never sends it to another. A new
address typed on the server screen is tried without the key in use; enter the key there to send it. A key
saved before ykode kept them per server goes to any server until you switch to another one.

A credential stored for the server in use takes precedence over `$LOCAL_LLM_API_KEY`, which is the fallback for CI
or when no auth file is used. The key is sent as `Authorization: Bearer …` on model and probe requests.
It is not a settings knob and is not shown in settings, logs, transcripts, or command environments.

## The settings screen

`/settings` lists every knob, grouped (model, context, tools, sessions, appearance) with
whether it applies now or at the next start, and opens the editor its kind wants: a switch turns over on
enter, a choice lists its options (the thinking levels, the themes with their colours)
and `←`/`→` steps through them, the tools list is a checklist, and a number or a length of time is
typed and checked before it is written. Typing finds a setting by its name, its key or what it does, and
`delete` takes one back to its default. The details say the value now, the default, where the value came from
and when a change applies.

## Every knob

| setting | default | what it does |
|---|---|---|
| `base_url` | `http://127.0.0.1:8080/v1` | the server ykode asks; a first session asks for it |
| `model` | the first one the server lists | model id |
| `thinking_level` | `high` | `off` `minimal` `low` `medium` `high` `xhigh` `max`: how deeply; see [thinking](#thinking) |
| `thinking_budget` | none | tokens the thinking phase may take; unset leaves it what the reply can spare |
| `theme` | `auto` | the screen's colours; see [themes](#themes) |
| `max_turns` | `0`, no limit | round-trips one ask may take before it is stopped as runaway |
| `max_tokens` | none | a cap on one reply; unset leaves it the room the window has left |
| `context.safety_margin` | `4096` | tokens kept free for the reply, never more than a quarter of the window |
| `stream_idle_sec` | `120` | silence before a stream counts as dead; a cold prompt wants more |
| `save_server_cache` | `false` | llama.cpp writes this conversation's cache to its disk on leaving and loads it on `--continue`; see [below](#the-servers-cache-across-runs) |
| `tools.disabled` | empty | tools the model is not offered, e.g. `exec_command` for a read-only project |
| `tools.read_lines` | `2000` | lines `read_file` returns when the model names no window |
| `tools.exec_timeout_sec` | `60` | seconds a command may run before it is cut; `exec_command` caps a larger one at 600 |
| `tools.keep_command_logs` | `24h` | how long a cut command's full output is kept |
| `tools.command_log_dir` | `$YKODE_HOME/logs` | where that output goes |
| `keep_sessions` | `720h` | how long a saved conversation survives |

## Flags

The same knobs from the command line: `--base-url`, `--model`, `--root`, `--max-turns`,
`--max-tokens`, `--ctx` (a window that overrides what the server reports), `--thinking`, `--thinking-budget`, `--no-think`.
The task and resume flags are not knobs: `-p TASK` answers one task on stdout and exits;
`-p -` reads that task from stdin, `--input FILE` reads it from a file, and `--json` writes one
structured result. `--continue ID` resumes a saved conversation (`last`, or enough of its id).
See [Noninteractive tasks](usage.md#noninteractive-tasks) and [Saved conversations](usage.md#saved-conversations).

## Thinking

Depth and length are two settings. `thinking_level` is how deeply the model thinks: every request
carries it as `reasoning_effort`, the word the level spells, and `off` goes as `none` together with
`chat_template_kwargs.enable_thinking: false`, since Qwen3.6's template reads only the switch.
`thinking_budget` is how many tokens that thinking may take, sent as both `reasoning_budget_tokens`
(strata, llama.cpp) and `thinking_budget_tokens` (radiance). Thinking is billed inside the reply, so
the cap is cut to leave the answer 1,024 tokens of it, or half when the reply has no more than that;
unset, the cap is just that room.

Each template takes its own words: Inkling 2 Mini all seven, Qwen3.8 27B and Flash-Next `low`,
`medium` and `xhigh`. When a server refuses a word, ykode asks again with the nearest one the model
takes (from the list the server names, as radiance does, or else along the levels), the deeper one when two are as near,
says so, and keeps that choice for the model for the rest of the run. A level never falls back to `none`,
and a model that takes no word at all is asked without the field. A fold sends the turns' own word:
a template may write it into the prompt, and a different word would miss the server's cache.

## The server's cache across runs

A llama.cpp server keeps the conversation it last read, so the next request reads only what is new.
`--continue` after a restart of either side reads the whole conversation again, which takes minutes on
a long one. With `save_server_cache: true`, leaving ykode asks the server to save its slot as
`ykode-<session>.bin`, and `--continue` loads it back before the first request. The server must run with
`--slot-save-path DIR`, and with a single slot, since ykode cannot tell which of several holds the
conversation; a long conversation's file is gigabytes. A refusal is said and costs nothing but the
cold read.

## Themes

`theme: auto` draws with ykode's own dark or light palette, picked from the background the terminal
reports. `ykode-dark` and `ykode-light` force one of them, and `terminal` uses only the terminal's
sixteen colours, so the screen follows the scheme the terminal already has. The others are the
well-known schemes — `dracula`, `nord`, `solarized-dark`, `solarized-light`, `gruvbox-dark`,
`gruvbox-light`, `catppuccin-mocha`, `catppuccin-latte`, `tokyo-night`, `one-dark`, `monokai` — and
each repaints the terminal's background and text colour while the screen is up, so it looks the same on
any terminal; leaving puts the terminal's own colours back. A theme applies at once: on `/settings`,
`enter` on the `theme` row lists them, and each is drawn as the cursor passes over it; `esc` goes back to
the one in use. ←/→ on the row steps through them.
