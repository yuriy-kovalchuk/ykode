# Tools

The model has seven tools. `/tools` shows exactly what it is told about each, and `tools.disabled` in the
[settings](settings.md) removes any of them.

| tool | what it does |
|---|---|
| `read_file` | reads a text file, 2,000 lines at a time by default, or a picture |
| `write_file` | creates a file or replaces a whole one |
| `edit_file` | replaces exact text, which must occur once in the file |
| `exec_command` | runs a shell command in the project: 60 seconds by default, 10 minutes at most |
| `plan` | keeps the checklist shown above the prompt |
| `ask_user` | asks you a question; not offered when nobody is there to answer |
| `read_earlier` | reads back, or searches, the part of the conversation that a summary replaced |

A result takes at most about a tenth of the context window. A command's longer output is cut in the middle
and saved whole under `~/.ykode/logs` for a day, where the model can look up the rest.

## What tools can reach

**Nothing asks before a tool runs.** ykode has no guardrails and makes no safety guarantees.

- **File tools** work inside the project (`--root`, by default the current folder). Paths and symbolic
  links that lead outside are refused.
- **Commands are not confined.** They run with your permissions and can reach your files, including those
  in `~/.ykode`, and the network. They start with `PATH`, `HOME`, `TERM` and `LANG` from your environment,
  and the variables you name in [`tools.pass_env`](settings.md#variables-for-commands). That keeps commands
  predictable; it does not hide anything from them, API keys included.

If you need isolation, run ykode in a container with only the project mounted.

Reads may run at the same time; writes and commands run one by one. Stopping a command also stops the
processes it started. One that a finished command left in the background keeps running.

## Pictures

If the model accepts images, you can show it one by:

- writing its path in a message: `@shot.png`, `@~/Desktop/shot.png`, `@"two words.png"`. It may be
  anywhere on your disk;
- pressing `ctrl+v` with a picture on the clipboard (needs `wl-paste` or `xclip` on Linux).

The model can also open pictures in the project with `read_file`. PNG, JPEG, GIF and WebP work, up to 12 MB
and 16 megapixels; large ones are scaled down. A model that takes no images is sent none, and ykode says so.
