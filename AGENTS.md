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
  the terminal. Keep the deferred `screen.Fini()` in `onScreen` and the signal
  handling in `notifySignals`.
- **Warnings go to stderr only after the screen closes**: in game mode the text
  would be lost.
- **A game writes only `<game>.yaml`**, through `Env.SaveConfig`, and only the
  keys the person changed. Never `games.yaml` nor the `.example` files.
- **No `init()` registration.** Games are listed explicitly in
  `cmd/games/registry.go`.
- Config: `${XDG_CONFIG_HOME:-~/.config}/games-cli/games.yaml` and `<game>.yaml`.
  The versioned `conf/*.yaml.example` files are copied by `install.sh` and never
  read at runtime. The database lives in the XDG data dir, and so do the sounds
  (`sounds/*.wav`), which `install.sh` overwrites on every run.

`sound` (system player), `config` (YAML load and save, plus `config/xdg`, the
user directories) and `tui` (`canvas`, `runloop`, `screentest`, the base of
`input`, dialog, menu, settings and footer hints) are modules of
`github.com/hatus/go-libs`; a fix in them is made there. `go.mod` pins the
versions: update one with `go get github.com/hatus/go-libs/<module>@vX.Y.Z &&
go mod tidy` and validate with `GOWORK=off`. A `go.work` outside the repository
is optional, for local library changes; never add a `replace` to `go.mod`.
`scripts/test-install.sh` builds with `GOWORK=off`; to try it against a local
`go-libs`, set `GOWORK` to the absolute path of your `go.work` file.

XDG variables count only when absolute, in the program and in `install.sh`
alike. Without an absolute base the directory is empty: check it before any
`filepath.Join`, which would turn it into a path in the current directory.

A `go-libs` bump is `chore(deps)`, which cuts no release; if it fixes something
users see, title the squash commit `fix(deps)`.

## Code conventions

The goal is code a newcomer reads once. `golangci-lint run` (`.golangci.yml`)
enforces part of this and must pass; never silence a linter without
`//nolint:<linter> // <reason>`.

**Language.** Identifiers in English; comments, commits and user-facing text in
pt-BR.

**Names.** Length follows scope.

- One or two letters only for: receivers (the same in every method of the
  type), indices of loops that fit in a few lines (`i`, `j`), coordinates
  (`x`, `y`) and the idioms `ok`, `err`, `ctx`, `db`, `tx`, `id`,
  `t *testing.T`, `w io.Writer`, `r io.Reader`.
- Everything else says what it holds: `opts` not `o`, `entry` not `e`,
  `match` not `m`, `word` not `w`, `canvas` not `c`. If the function body also
  needs the `canvas` package, name the value `target`.
- Unexported bool struct fields read as a question: `isFocused`, `hasFruit`,
  `canWrap`.
- No stuttering: `snake.Game`, not `snake.SnakeGame`.

**Functions.** One job each, about 40 lines. At most 4 parameters, `ctx` not
counted (beyond that, pass a struct); drawing helpers that take a canvas plus
coordinates and sizes are exempt. Return early and drop `else` after `return`.
Name the parts of a condition that mixes `&&` and `||`.

**Files.** One responsibility per file. Methods of a type may be spread over
files of the same package (`session.go`, `modal.go`, `record.go`). Split a file
that passes ~400 lines.

`_test.go` files are exempt from the length limits, and may use short names when
the meaning is obvious from the next lines.

**Layers.**

- `rules.go` is pure: no tty, clock or I/O; the RNG is injected.
- `session.go` is the state machine, testable without a terminal.
- `draw.go` only draws.
- Persistence and files live in `internal/score`, `internal/config` and
  `internal/backup`.
- Dependencies come in as values (`deps`, `game.Env`, `Options`). Add an
  interface, on the consumer side, only when there are two implementations or a
  test needs one.

**Config keys.** Each game declares constants for its schema keys
(`boardKey = "board"`); no key literal outside the schema and those constants.

**Magic values.** A domain number gets a named constant. Layout arithmetic in
drawing code may stay literal.

## Commands

```bash
go mod tidy -diff
go build ./...
go vet ./...
golangci-lint run                            # also checks gofmt
go test -race ./...
bash scripts/test-install.sh                 # install.sh against a local release
shellcheck install.sh scripts/*.sh
goreleaser release --snapshot --clean        # 4 binaries in dist/
bash scripts/check-packages.sh               # contents of the 4 packages in dist/
bash scripts/third-party-licenses.sh         # writes THIRD_PARTY_LICENSES
bash scripts/test-third-party-licenses.sh    # that script, including a missing license
bash scripts/test-temp-guard.sh              # the tests stop if mktemp -d fails (run by test-install.sh)
make gif                                     # re-record the README GIFs and stills in docs/assets/ (vhs, python3)
```

Environment overrides used by tests and manual runs: `GAMES_CLI_CONF` (config
dir), `GAMES_CLI_DB` (database path), `GAMES_CLI_SOUNDS` (sounds dir), `HOME` (install target). Always set the
first two to temporary paths when running the game by hand: the real
`scores.db` is only read from a copy.

Screen captures (text and style) are stored in `testdata/*.golden` and compared
by `screentest.Assert`; `UPDATE_SNAPSHOTS=1 go test ./...` rewrites them, only
when the change on screen is intended.

## Layout

| Path | Role |
|---|---|
| `.golangci.yml` | linters and thresholds behind the code conventions |
| `cmd/games/` | dispatcher (`main.go`: `(*app).run(args) int`), `registry.go`, `data.go` (scores/backup/restore), `play.go` (screen and signals) |
| `internal/config/` | on top of `go-libs/config`: common keys, config dir, defaults → `games.yaml` → `<game>.yaml` |
| `internal/score/` | `Best` (the record a game read and the rule for beating it), SQLite scores, `PRAGMA user_version` migrations, WAL |
| `internal/backup/` | `games backup` / `games restore` (`--merge`, `--force`), tar.gz format 1: `create.go`, `restore.go` (database), `canonical.go` (validation and the canonical copy), `saved.go` (the `.bak` copies), `restore_config.go` (`.yaml`), `archive.go`, `files.go` |
| `internal/input/` | tcell events → typed events, on top of `go-libs/tui/input`: `Translate` (adds `P` pause and `?` help) and `Typing` (every printable rune, Backspace, paste) and `Placing` (`Translate` with space as `Place`, so `p` never drops a piece) |
| `internal/loop/` | fixed tick, pause states (`running`/`paused`/`resuming`), injectable clock |
| `internal/ui/` | game screens: pause, countdown, help, `Sair?`, game over, typing result (`typing.go`); every box is a `go-libs/tui` `Dialog` |
| `internal/game/` | `Game` and `Env`, the contract between `games` and each game; every game runs on the event loop of `go-libs/tui/runloop` |
| `internal/game/snake/` | `rules.go` (pure, injectable RNG), `session.go` (state machine, no tty: struct, clock, new game), `events.go` (keys and focus), `modal.go` (help, quit, settings), `record.go` (scores), `draw.go`, `settings.go` (dialog rows), `play.go` |
| `internal/game/typer/` | typing test: `rules.go` (pure, injectable RNG, no clock), `session.go` (state machine, no tty), `draw.go`, `records.go` (history screen), `play.go`, `words/*.txt` (lists written for this repo: never copy another program's) |
| `internal/game/blocks/` | turn-based piece puzzle, no `internal/loop`: `pieces.go` (the shapes), `rules.go` (pure, injectable RNG), `session.go` (state machine; the clock only measures the duration), `events.go`, `record.go`, `draw.go` (wide and narrow layouts; the board scales 1x to 4x with the terminal), `config.go`, `play.go` |
| `internal/sound/` | effect names, sounds dir and on/off switch on top of `go-libs/sound` |
| `sounds/` | the `.wav` files shipped in the release, generated by `scripts/sounds` (`make sounds`), never edited by hand |
| `scripts/sounds/` | dev-only synthesizer for `sounds/`; integer math so the output is byte-identical everywhere |
| `install.sh` | release download + sha256 + install (bash 3.2, body inside `main`) |
| `scripts/third-party-licenses.sh` | license texts of Go and of every third-party module linked on the 4 targets → `THIRD_PARTY_LICENSES` (generated, ignored by Git) |
| `scripts/check-packages.sh` | asserts the exact file list of the 4 packages in `dist/` |
| `scripts/demo/` | README GIFs and stills: `snake.tape`, `typer.tape` and `blocks.tape` (vhs, each saves a GIF; the first two, a PNG too), `autopilot.py` (pty proxy that plays by reading the screen with `pyte`: it finds the snake by the `draw.go` colors, the typer cursor by reverse video and the blocks pieces by their place in the wide layout, so update it when the drawing changes), fake `games` wrapper, recording config. Dev-only, never shipped |

## Adding a game

Create a package like `internal/game/snake` with a `Definition() game.Game`
(`Name` matching `^[a-z0-9][a-z0-9-]*$` and not a subcommand, one-line
`Description`, `Schema`, `Size` (nil if it fills the terminal), `Play`), add it to `builtinGames()` in
`cmd/games/registry.go`, and add `conf/<name>.yaml.example` with every schema
key at its default value (`TestExampleConfigsMatchSchemas` checks it). Keep the
rules in pure code and test them without a tty; draw the session on a simulated
screen (`screentest.New` from `go-libs/tui`).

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
`release-please-config.json`. The bot opens that PR with `GITHUB_TOKEN`, so its
CI run waits for someone with write access to approve it; the required checks
must pass before the merge.

Archives are named `games_<os>_<arch>.tar.gz` with no version, so `install.sh`
can fetch `releases/latest/download/…`. The version comes from
`-ldflags "-X main.version=…"`.

**Build.** The release checks out the tag (`tag_name` from release-please, or the
`workflow_dispatch` input) and compiles the committed `go.mod` and `go.sum`:
no release step runs `go mod tidy` or edits them. The only GoReleaser hook
writes `THIRD_PARTY_LICENSES`; it fails the release when a linked module has no
license file.

**Third-party licenses.** Every package carries `THIRD_PARTY_LICENSES`.
`install.sh` copies it to the data dir only when the package has it, because
the script on `main` also installs older releases. Modules under
`github.com/hatus/` are first-party and left out. A new dependency with a
copyleft license needs the maintainer's decision: the script collects texts, it
does not judge them.

**Pinned versions.** GoReleaser `v2.20.7` (in `ci.yml` and `release.yml`, change
both), golangci-lint `v2.15.0`, and every Action by commit SHA with its version
in a comment (Dependabot updates both; the GoReleaser and golangci-lint
versions are bumped by hand). `govulncheck-action` still installs the latest
`govulncheck`.

**CI.** `ci.yml` runs on pull requests (release PRs included), pushes to `main`
and weekly. On Linux it also builds the 4 packages with
`goreleaser release --snapshot --clean`, which publishes nothing, checks their
contents and asserts that `go.mod` and `go.sum` did not change.
