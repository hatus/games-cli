# AGENTS.md

Guidance for coding agents working in this repository.

## What this repo is

Terminal games (`games snake`, …) in Go, shipped as one static binary
(`games`) for macOS and Linux, amd64 and arm64. `install.sh` downloads the
release and installs it at `~/.local/bin/games`. The terminal layer is
`tcell/v3`; scores live in SQLite (`modernc.org/sqlite`, no CGO); config is YAML
(`go.yaml.in/yaml/v3`). The CLI uses only the standard library, no cobra.

Commit messages (Conventional Commits), code comments, README and user-facing
texts are in Portuguese (Brazilian). Commit only when the user asks.

## Hard rules

- **The games never detect nor call whoever launches them.** Other tools may
  know about games-cli, never the other way around. The only contract is the
  `games` binary: `games list` prints `name<TAB>description`, one game per
  line, `games size <name> <cols> <rows>` prints `cols rows` (what the game
  uses in a terminal that big; it can exceed it when a fixed board does not
  fit) and `games <name>` plays. Pausing when the terminal loses focus works
  through focus reporting (`EnableFocus` / `EventFocus`), which any terminal sends.
- **One game loop goroutine.** A `panic` in another goroutine would not restore
  the terminal. Keep `defer screen.Fini()` and the signal handling in `start`.
- **Warnings go to stderr only after the screen closes**: in game mode the text
  would be lost.
- **A game writes only `<game>.yaml`**, through `Env.SaveConfig`, and only the
  keys the person changed. Never `games.yaml` nor the `.example` files.
- **No `init()` registration.** Games are listed explicitly in
  `cmd/games/registry.go`.
- Config: `${XDG_CONFIG_HOME:-~/.config}/games-cli/games.yaml` and `<game>.yaml`.
  The versioned `conf/*.yaml.example` files are copied by `install.sh` and never
  read at runtime. The database lives in the XDG data dir.

## Commands

```bash
go vet ./...
golangci-lint run
go test -race ./...
bash scripts/test-install.sh                 # install.sh against a local release
shellcheck install.sh scripts/*.sh
goreleaser release --snapshot --clean        # 4 binaries in dist/
make gif                                     # re-record the README GIFs and stills in docs/assets/ (vhs, python3)
```

Environment overrides used by tests and manual runs: `GAMES_CLI_CONF` (config
dir), `GAMES_CLI_DB` (database path), `HOME` (install target). Always set the
first two to temporary paths when running the game by hand: the real
`scores.db` is only read from a copy.

## Layout

| Path | Role |
|---|---|
| `cmd/games/` | dispatcher (`main.go`: `run(args, stdout, stderr) int`), `registry.go`, `data.go` (scores/backup/restore), `play.go` (screen and signals) |
| `internal/config/` | schema (flat dotted keys), defaults → `games.yaml` → `<game>.yaml`, validation with warnings; `save.go` edits `<game>.yaml` keeping comments |
| `internal/score/` | SQLite scores, `PRAGMA user_version` migrations, WAL |
| `internal/backup/` | `games backup` / `games restore` (`--merge`, `--force`), tar.gz format 1 |
| `internal/input/` | tcell events → typed events: `Translate` (arrows, WASD/hjkl, pause, focus) and `Typing` (every printable rune, Backspace, paste) |
| `internal/canvas/` | cell writer over tcell; writing on half of a wide glyph erases the whole glyph |
| `internal/loop/` | fixed tick, pause states (`running`/`paused`/`resuming`), injectable clock |
| `internal/ui/` | boxes, pause, countdown, help, `Sair?`, "terminal pequeno", game over, menu, settings dialog (`settings.go`), typing result (`typing.go`); every notice box goes through `dialog.go` |
| `internal/game/` | `Game` and `Env`, the contract between `games` and each game; `run.go` is the one event loop every game uses |
| `internal/game/snake/` | `rules.go` (pure, injectable RNG), `session.go` (state machine, no tty), `draw.go`, `settings.go` (dialog rows), `sound.go`, `play.go` |
| `internal/game/typer/` | typing test: `rules.go` (pure, injectable RNG, no clock), `session.go` (state machine, no tty), `draw.go`, `records.go` (history screen), `play.go`, `words/*.txt` (lists written for this repo: never copy another program's) |
| `internal/screentest/` | tcell `SimulationScreen` helpers for tests |
| `install.sh` | release download + sha256 + install (bash 3.2, body inside `main`) |
| `scripts/demo/` | README GIFs and stills: `snake.tape` and `typer.tape` (vhs, each saves a GIF and a PNG), `autopilot.py` (pty proxy that plays by reading the screen with `pyte`: it finds the snake by the `draw.go` colors and the typer cursor by reverse video, so update it when the drawing changes), fake `games` wrapper, recording config. Dev-only, never shipped |

## Adding a game

Create a package like `internal/game/snake` with a `Definition() game.Game`
(`Name` matching `^[a-z0-9][a-z0-9-]*$` and not a subcommand, one-line
`Description`, `Schema`, `Size` (nil if it fills the terminal), `Play`), add it to `builtinGames()` in
`cmd/games/registry.go`, and add `conf/<name>.yaml.example` with every schema
key at its default value (`TestExampleConfigsMatchSchemas` checks it). Keep the
rules in pure code and test them without a tty; test the session with the
`SimulationScreen`.

Pause reasons in `internal/loop`: `focus` (focus-out; focus-in resumes it),
`user` (`p`/space/`P`; only `p`/space resume it) and `small` (terminal too
small; the game resumes it). Leaving a pause always goes through a 3 s
countdown.

## Release

`.github/workflows/release.yml` runs release-please on every push to `main`:
it keeps a release PR open with the next version (from the Conventional
Commits) and `CHANGELOG.md`. Merging that PR creates the tag and a **draft**
GitHub release (`draft` + `force-tag-creation`), and goreleaser attaches the
binaries and publishes it in the same job (`use_existing_draft`;
`release.mode: keep-existing` keeps the release-please notes), so
`releases/latest` never points at a release without binaries. Never tag by
hand nor edit `CHANGELOG.md` or `.release-please-manifest.json`; config in
`release-please-config.json`. Archives are
named `games_<os>_<arch>.tar.gz` with no version, so `install.sh` can fetch
`releases/latest/download/…`. The version comes from
`-ldflags "-X main.version=…"`.
