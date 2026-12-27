# How ykode works

A map for someone about to change the code. The rules to follow while doing it are in
[`AGENTS.md`](AGENTS.md); what the program does for its user is in [`docs/`](docs/usage.md).

ykode is a loop. The model is asked, its answer may call tools, the tools run, their results join the
conversation, and it is asked again until it answers without calling one. Four decisions shape the rest:

| decision | what it means |
|---|---|
| **Requests are byte-stable** | the system prompt, tool list and earlier messages never change mid-session, so the server's prompt cache keeps matching |
| **One streaming path** | one request shape and one stream reader, with no provider branches |
| **One root** | file tools reach the project through a single `*os.Root` |
| **One owner per turn** | one goroutine changes the conversation while a turn runs; anything else is refused |

## Packages

```mermaid
flowchart TB
  MAIN["cmd/ykode"] --> APP["app: one run, start to finish"]
  APP --> TUI["tui: the screen"]
  APP --> CLI["cli: no screen"]
  APP --> AGENT["agent: the loop, the budget, folding"]
  APP --> CONFIG["config: settings"]
  TUI --> AGENT
  CLI --> AGENT
  AGENT --> TOOLS["tools"]
  AGENT --> LLM["llm: requests and streaming"]
  AGENT --> SESSION["session: the log on disk"]
  AGENT --> SKILLS["skills"]
```

Dependencies go one way. The front ends only consume the agent's events (`agent/events.go`), and nothing below
`app` knows that both exist. `AGENTS.md` lists every package.

## Starting

`app.Run` (`app/run.go`) does everything before a front end starts:

1. Load the settings, and ask about a project file that wants more than it is trusted with.
2. If no server was named and there is a screen, open the setup screen.
3. Delete expired logs, sessions and pasted pictures.
4. Ask the server for its models, the context window and whether the model takes images.
5. Open the project root, and read the instruction files and skills.
6. Build the agent, whose system prompt is now fixed. With `--continue`, replay the saved conversation.

## A turn

The loop is `ask` in `agent/turn.go`.

```mermaid
flowchart TD
  ASK["add the request to the conversation"] --> PREP["prepareTurn: add messages typed meanwhile,<br/>fold or drop old ones if out of room"]
  PREP --> CHAT["send the request, stream the reply"]
  CHAT --> CALLS{"tool calls?"}
  CALLS -->|yes| RUN["run them, add the results"]
  RUN --> PREP
  CALLS -->|"no, it answered"| DONE["the turn ends"]
  CALLS -->|"no answer, only thinking"| NUDGE["add a note asking it to carry on,<br/>twice at most"]
  NUDGE --> PREP
```

- **The conversation changes only between requests**, in `prepareTurn`, never during one.
- **A tool never fails the turn.** An error, a refusal or an unknown tool becomes text the model can act on.
- **A batch of reads runs together.** One write or command in it makes the whole batch run in order.
- **A call written as text** is run as the call it meant, and the markup is removed (`textcalls.go`). Markup
  inside code is left alone.
- **A reply cut at its token limit** does not have its calls run; each is answered with the reason.
- **Runaways are stopped:** an answer that repeats a line (`stuckreply.go`), a tool call that never stops
  writing the same lines (`callrepeats.go`), and identical rounds (`samecalls.go`).
- **A server that refuses the request as too long** gets one more try, after making room.

Messages typed during a turn are queued by `Steer` and join at the next request. `SendNow` also cancels the
reply in progress and drops it, so one server slot is enough; a running tool is left to finish. Which slash
commands must wait for the turn is a column of the table in `agent/commands.go`, enforced in one place in
`tui/run.go`.

## Requests

`request` in `agent/budget.go` builds the body, and `ChatRequest.MarshalJSON` in `llm/types.go` writes it.
What is sent differs from what is kept in three ways:

- A picture read by a tool goes in a user message after the results, because tool messages take only text.
- Pictures the model cannot take are left out, but stay in the conversation in case you switch models.
- Internal result numbers are not sent.

News such as the date and the git state goes with the newest request (`environment.go`), never in the system
prompt. If a server refuses a `reasoning_effort` value, the nearest one it takes is used for the rest of the
run (`effort.go`).

## Fitting the window

All limits derive from the context window (`agent/budget.go`, `agent/history.go`, `tools/result.go`):

- A reserve is kept free for the reply.
- A tool result may take about a tenth of the window. Tools share this limit and never compute their own.
- Size is estimated from the server's last real token count, plus the bytes added since divided by the ratio
  that count showed.

When room runs out, the older part is **folded** (`agent/compact.go`): the model is sent the conversation
exactly as before plus one instruction to summarise it, so the cache still matches. The newest calls, the
original request, messages you added during the turn, the plan and the list of touched files are kept. A summary
that saves nothing is refused. If folding is not enough, the oldest calls are **dropped**, each together with
its results.

What was folded or dropped is still in the session log. `read_earlier` replays it (`session/past.go`) and shows
the model only what is gone, back to the last `/reset`. The tool is offered from the first request, because the
tool list cannot change at a fold; the summary ends with a line that points to it.

## The session log

`internal/session` appends one JSON line per message. The file is never rewritten: a change is a new line that
names a position, so replaying the log gives exactly what was last sent.

| line | meaning |
|---|---|
| `root`, `format` | the header; a newer format is refused |
| a message | added to the conversation |
| `boundary` | the conversation was folded, rewritten or cleared; it goes on from the messages this line keeps |
| `removed` | old messages were dropped |
| `revised` | one message was replaced |
| `bytes_per_token` | the measured ratio, for the next run's estimates |

## Tools

Each tool is one file in `internal/tools`. Its class (`tools/class.go`) says whether it reads, writes, runs
something or only talks, which decides what may overlap; an unknown name gets the strictest treatment.

`*os.Root` keeps the file tools' paths in the project. It is not a guardrail, and ykode has none:
`exec_command` runs outside it with your permissions. Each command gets a short environment, plus what
`tools.pass_env` names, and its own process group, so stopping it stops its children. A file is changed by
renaming a finished copy over it (`tools/replace.go`), except where a rename would break a link or an owner. `/jobs` uses
the same launcher but belongs to the user, and the model is not offered it.

## Settings

Every setting is one row in `config/catalogue.go`. The loader, the settings screen and the "applies now"
marker all read that table. Keys that could redirect a run are held back from a project's file until you trust
it, and trust is tied to the file's hash (`config/trust.go`).

## The screen

`internal/tui` is a Bubble Tea program. Events arrive through `Hub`, and streamed text is drawn at most 30
times a second. The transcript keeps its drawn rows and redraws from the first entry that changed, so a frame
costs the same in a long session. ykode takes mouse reporting for the wheel, which disables the terminal's own
selection, so it marks and copies text itself (`selection.go`).
