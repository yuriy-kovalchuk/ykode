# Installing

ykode runs on Linux and macOS. There is no Windows version.

## From source

You need Go 1.27 or newer.

```sh
git clone https://github.com/yuriy-kovalchuk/ykode && cd ykode
make install       # builds, then copies ykode to ~/.local/bin
ykode --version
```

`make build` only builds `bin/ykode`. `make uninstall` removes the binary; `make uninstall PURGE=1` also
deletes `~/.ykode`, with your settings and conversations.

`scripts/install.sh` does the clone and install in one step; `--add-to-path` also adds the folder to your
shell's `PATH`.

## From a release

The [Releases](https://github.com/yuriy-kovalchuk/ykode/releases) page has binaries for Linux (`amd64`,
`arm64`) and Apple silicon, with `SHA256SUMS` and a cosign signature for each. To check a download, set
`f` to its name:

```sh
f=ykode-linux-amd64-v0.1.5
cosign verify-blob "$f" --bundle "$f.sigstore.json" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github\.com/yuriy-kovalchuk/ykode/\.github/workflows/cd\.yml@refs/tags/v'
```

## The server

ykode needs an OpenAI-compatible server with:

- `/v1/chat/completions`, streaming, with tool calls (some servers need these switched on);
- `/v1/models`, which lists the models;
- image input, only if you want to show the model pictures.

The context window is read from the server. If it reports none, or the wrong one, pass `--ctx N`.
If the server needs an API key, see [API key](settings.md#api-key).
