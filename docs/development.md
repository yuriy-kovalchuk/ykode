# Developing

The rules for changing the code are in [`AGENTS.md`](../AGENTS.md); how the program works is in
[`ARCHITECTURE.md`](../ARCHITECTURE.md).

| command | what it does |
|---|---|
| `make check` | the gate: vet, formatting, tests, and lint when `golangci-lint` is installed |
| `make race` | the tests with the race detector |
| `make cover` | test coverage |
| `make audit` | outdated dependencies and known vulnerabilities; needs the network, and Docker for the second |
| `make release` | builds the release binaries into `dist/` |
| `make install-hooks` | checks commit subjects, and runs the gate before a push |

## Releasing

1. In `CHANGELOG.md`, move the `[Unreleased]` entries under `[X.Y.Z] - YYYY-MM-DD`, and commit.
2. `git tag vX.Y.Z && git push origin vX.Y.Z`

CD runs the gate again, then publishes the signed binaries with that changelog section as the notes. A tag
without a section is refused.
