# Commands and keys

## How a turn runs

A model answers, asks for tools, the loop runs again, and its thinking is shown apart from its answer.
A reply that ends after its thinking, with no call and no answer, is not kept: the same request is sent
again, at most twice per stall, because a kept one teaches the model that a turn may end there.
Requests stay byte-stable: the system prompt and the tool list never change mid-session, and news
about the date or the git state travels on the newest ask, so the server's prompt cache keeps hitting.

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
| `/settings [list \| key]` | the settings screen, where every knob is changed; `list` prints every one, a key explains it |
| `/create-local-setting` | make `.ykode/settings.yaml` for this project |
| `/reset` | forget the conversation; the screen asks first |
| `/exit`, `/quit` | quit |

Leaving a session that saved anything ends with the command that resumes it, alone on the last line,
so the whole line can be copied: `ykode --continue s20261127-101010 --root /path/to/project`.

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
