# gorun

Compile-on-change runner for Go files and command packages.

```
gorun script.go [args...]
gorun ./cmd/command-folder [args...]
```

Both forms ask Go to build before launching. Directory runs build the entire `main` package and pick up changes to sibling files and imports. The program runs in the caller's working directory.

## Install

```bash
go install github.com/Submersible/gorun@latest
```

Or build from source:

```bash
git clone https://github.com/Submersible/gorun.git
cd gorun
go build -o gorun .
cp gorun ~/.local/bin/
```

## How it works

gorun uses one output path per source file or package directory. Go checks the inputs and reuses the executable when it is current. A rebuild replaces the old executable. Cache entries for earlier paths can be removed with `gorun --clean`.

## Commands

```
gorun <file.go> [args...]      Run a Go file (compile if needed)
gorun <package-dir> [args...]  Run a Go command package
gorun --clean                Remove all cached binaries
gorun --list                 List cached binaries and sizes
gorun --version              Print version
```

## Environment

| Variable | Default | Description |
|---|---|---|
| `GORUN_CACHE` | `~/.cache/gorun` | Cache directory for compiled binaries |
| `GORUN_FLAGS` | *(empty)* | Extra flags for `go build` (e.g. `-ldflags="-s -w"`) |

gorun replaces itself with the compiled program using `exec`.

## Use cases

- **Status lines** — fast-refreshing scripts that run every second
- **Dev tools** — one-off utilities that don't need a full project
- **Prototyping** — iterate on a single file with compiled-language speed
- **CLI scripts** — replace bash/python scripts with type-safe Go

## Requirements

- Go 1.22+ (uses `go build` under the hood)

## License

MIT
