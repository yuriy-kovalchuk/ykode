<p align="center">
  <img src="assets/icon.svg" alt="ykode icon" width="96">
</p>

# ykode

A terminal coding agent for models you run yourself. It connects to any server that speaks the OpenAI
chat completions API with streaming and tool calls, and to nothing else: no account, no telemetry.

The model reads and edits files in one project, runs commands, and keeps going until it answers.
ykode is a single Go binary. It is experimental: settings and the session format may change between
0.x releases.

## Quick start

You need Linux or macOS, Go 1.27 or newer, and a running server.

```sh
git clone https://github.com/yuriy-kovalchuk/ykode && cd ykode
make install    # puts ykode in ~/.local/bin
ykode           # asks for the server on the first run
```

The default address is `http://127.0.0.1:8080/v1`. A context window of 16k tokens is the practical
minimum; 32k or more is comfortable.

```sh
ykode -p "what does main.go do?"   # answer one task and exit
ykode --continue last              # resume the last conversation
```

Inside ykode, `/help` lists the commands, `f1` the keys, and `/settings` changes everything else.

## Safety

ykode has no guardrails and makes no safety guarantees. Nothing asks before a tool runs. File tools work
inside the project, but commands run with your permissions and can reach your files, your keys and the
network. If you need isolation, run ykode in a container.

## Documentation

- [Installing](docs/install.md)
- [Using ykode](docs/usage.md): commands, keys, sessions, scripts
- [Settings](docs/settings.md)
- [Tools](docs/tools.md)
- [Skills](docs/skills.md)
- [Developing](docs/development.md) and [how it works](ARCHITECTURE.md)
- [Changelog](CHANGELOG.md)

## Licence

MIT, see `LICENSE`.
