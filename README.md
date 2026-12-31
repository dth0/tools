# tools

Small command-line tools, in one Go module.

| Tool | Description |
|---|---|
| [`repos`](cmd/repos/README.md) | Fuzzy picker and cloner for local git repositories |

## Install

Requires Go.

```sh
make install                         # every tool, to ~/.local/bin
make install-repos                   # just one
make install BINDIR=/usr/local/bin   # somewhere else
make uninstall                       # remove them again (or uninstall-repos)
```

## Development

```sh
make build    # every tool, to ./bin (or `make repos` for one)
make test     # go test ./...
make vet      # go vet ./...
```

### Layout

- `cmd/<tool>/`: one directory per tool, with its `main` package, tests and
  README. The Makefile picks up new tools automatically.
- `internal/`: packages shared between tools.

Code used by only one tool stays in `cmd/<tool>/`. It moves to `internal/`
when it's clearly generic or a second tool needs it.
