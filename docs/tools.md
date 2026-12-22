# Tools

Six tools, in one file each. `/tools` shows what each description costs the prompt, and
`tools.disabled` ([settings](settings.md)) takes any of them off the list the model is offered.

| tool | what it does |
|---|---|
| `read_file` | a file as text, from a line offset, capped at 2000 lines by default (`tools.read_lines`). A png, jpeg, gif or webp goes to the model as an image instead, sized down for a vision encoder |
| `write_file` | creates or replaces a whole file, making parent directories |
| `edit_file` | exact replacement: each `old_text` is copied from a read and must occur once, so a wrong guess fails instead of rewriting the wrong lines |
| `exec_command` | one `sh -c` command in the project root, 60 s by default (`tools.exec_timeout_sec`), output cut to a budget that scales with the window |
| `plan` | the model's own checklist, kept in memory and shown beside the prompt. After six rounds of calls with a step still open and no plan call, the newest result reminds the model which step the plan is on |
| `ask_user` | one question, with choices, answered in the box below the bar |

`write_file` refuses to replace an existing file when reading its old contents fails; only a missing
file is treated as a new one.

A line too long for the result budget is shown up to the cut, with a note saying how much is missing. A foreground
process a command leaves running in the background keeps running; the note says so when it still holds the output.
Long-running commands can instead be managed as user-controlled `/jobs`; see [Commands and keys](usage.md).

## Confinement

Every path is project-relative and confined to `--root` through one `*os.Root`: no path walks out, no
symlink lands outside it, and a path outside `--root` is refused rather than asked about — a file the
model must reach belongs in the project, or `exec_command` can read it. Nothing asks before a tool
runs. Foreground reads may run together; foreground writes and commands never do. User-managed
`/jobs` processes are separate and can outlive a turn. A command is not confined the way a file
tool is: it runs with your permissions, in an
environment reduced to `PATH`, `HOME`, `TERM` and `LANG`, and its output is cut to a tenth of the
window (4.8 KB at a 4k context, 51.2 KB at 128k, 12 KB when the window is unknown), head and tail
kept, with the whole of it saved under `$YKODE_HOME/logs` for 24 h (`tools.command_log_dir`,
`tools.keep_command_logs`) and its path handed to the model.

## Pictures

A vision model sees a picture three ways: `read_file` on one, `@path` in an ask (`@shot.png`,
`@~/Desktop/shot.png`, `@"a name with spaces.png"`), and `ctrl+v` with a picture on the clipboard, which
saves it under `~/.ykode/pastes` for a day and types its `@path` into the box, where it can be read and
taken out before the ask goes. A path in an ask is yours, so it may lie outside `--root`, unlike one the
model names. `ctrl+v` reads the clipboard with `osascript` on macOS, `wl-paste` on Wayland and `xclip`
elsewhere; with text there, it pastes the text. A model that reads no pictures is sent none, and the
screen says so. Images larger than 16 megapixels are refused from their header before decoding, and
PNG/JPEG selection compares the base64 payloads actually sent against the 4 MiB cap.
