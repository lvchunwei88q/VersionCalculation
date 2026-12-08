# vcalc

Derive a software version from git history — locally, from a single binary, with
no dependencies, no configuration file and no changes to the repository it
inspects.

[中文文档](README.zh-CN.md)

**Status: early development.** `init` and `list` work. Nothing else exists yet;
see [Roadmap](#roadmap).

## Why

Most version tools read commit messages (Conventional Commits) and infer what a
commit meant. That works exactly as long as every message is well formed — once
the convention drifts, the numbers stop meaning anything.

`vcalc` never guesses. The change type of a commit is a decision a human makes,
once, and the tool remembers it. Everything else is arithmetic: the version of a
commit is a pure function of its position in history and the change types of the
commits before it.

History starts at **0.0.0.0**. There is no baseline file, no config, no tag
required — the same commit yields the same version on any machine, in any clone,
at any time.

## Requirements

- Go 1.21 or newer (developed against 1.27)
- `git` on `PATH`
- The directory you run it in must be inside a git repository

## Build

```bash
git clone <this repo> VersionCalculation
cd VersionCalculation

# Windows
go build -trimpath -ldflags "-s -w" -o vcalc.exe ./cmd/vcalc

# Linux / macOS
go build -trimpath -ldflags "-s -w" -o vcalc ./cmd/vcalc
```

`-trimpath` strips local paths from the binary, `-s -w` drops the symbol table
and debug info. The result is one static file with no runtime dependencies —
copy it anywhere and it runs. (About 2.0 MB on windows/amd64.)

The `VERSION` file is embedded into the binary (see [Versioning vcalc
itself](#versioning-vcalc-itself)), so rebuild after changing it.

Install into `$GOBIN` instead:

```bash
go install ./cmd/vcalc
```

Cross-compile from any host:

```bash
# bash
GOOS=linux   GOARCH=amd64 go build -o vcalc-linux   ./cmd/vcalc
GOOS=darwin  GOARCH=arm64 go build -o vcalc-macos   ./cmd/vcalc

# PowerShell
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o vcalc-linux ./cmd/vcalc
```

## Usage

`cd` into the repository you want to version, then:

### `vcalc init`

Creates the cache directory inside `.git` and touches nothing else. Run it once
per repository.

```console
$ vcalc init
initialised E:/work/myproject
  cache  E:\work\myproject\.git\vcalc\types

oldest commit is 0.0.0.0, every later commit bumps it by its change type
next: vcalc list
```

No file is created, none is read. `list` would create that directory on demand
anyway; `init` exists so the setup step is explicit and you can see where the
answers are kept.

If the cache already holds answers, `init` asks before discarding them:

```console
$ vcalc init
initialised E:/work/myproject
  cache  E:\work\myproject\.git\vcalc\types

the cache already holds 3 answer(s)
delete them and start over? [y/N] y
deleted 3 answer(s)

oldest commit is 0.0.0.0, every later commit bumps it by its change type
next: vcalc list
```

Only an explicit `y` (or `yes`) deletes. An empty line, `n`, or input running out
keeps everything — the answers are the one thing in this tool that cannot be
recomputed, so the safe answer is the default.

### `vcalc list`

Walks every commit reachable from `HEAD`, oldest first, and prints the version
each one would carry. Commits that have not been classified yet are asked about
on the spot.

```console
$ vcalc list
[2/4]  22c00b2  add parser for version strings
  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5): 3

[3/4]  259bc47  fix crash on empty tag
  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5): 2

[4/4]  685d20e  update README
  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5):

COMMIT    VERSION       TYPE       SUBJECT
30fea81   0.0.0.0       base       initial commit
22c00b2   0.0.1.0       fix        add parser for version strings
259bc47   0.1.0.0       api        fix crash on empty tag
685d20e   0.1.0.1       chore      update README

4 commits, latest version 0.1.0.1
saved E:\work\myproject\.git\vcalc\list.log
      E:\work\myproject\.git\vcalc\v
```

The same report is written to `.git/vcalc/list.log`, and the version it ended
with goes to `.git/vcalc/v` — just the number, nothing else, so a build script
can read it directly. Both files are overwritten on every run.

`[2/4]` is the position of the commit in history, one-based, so it matches the
row number of the table below. The oldest commit is always `0.0.0.0` and is never
asked about.

The prompt accepts a number `1`–`5`, a type name, or any alias. Empty input means
`chore`. Wrong input re-asks instead of aborting. Each answer is written to disk
immediately, so an interrupted run resumes where it stopped — no question is ever
asked twice.

### `vcalc write [--file NAME]`

Copies the version from the last `list` run into a file in the repository root.
It is named `VERSION` unless you say otherwise.

```console
$ vcalc write
wrote E:\work\myproject\VERSION (0.1.0.1)

$ vcalc write --file version.txt
wrote E:\work\myproject\version.txt (0.1.0.1)
```

- It reads `.git/vcalc/v`, so `list` has to have run at least once. Otherwise it
  fails with "no version computed yet".
- `--file` is relative to the repository root; absolute paths are rejected, so a
  typo can never scatter files outside the project.
- The file is written only when you ask. Whether to commit it is your call — for
  a released build it is usually worth committing, so the number is visible to
  anyone who only reads the tree.
- It is a one-way export. vcalc never reads that file back; the version stays a
  function of history.

### `vcalc version` — `-v`, `--version`

Prints the version of the tool itself, not of the project in the current
directory:

```console
$ vcalc version
vcalc 1.6.1.0 (go1.27.4 windows/amd64)
```

The number is not written into the source. `VERSION` is compiled into the binary
with `go:embed` (see `version.go` at the module root), so a build reports what the
file said at build time no matter which directory the binary runs from. Changing
`VERSION` takes effect on the next build.

### `vcalc help` — `-h`, `--help`

Prints usage. Running `vcalc` with no arguments does the same.

## Version rules

Versions have four segments, `MAJOR.MINOR.PATCH.BUILD`. Four rather than SemVer's
three because ordinary work — a debug build, a docs tweak — still needs to move
the number, and it must not look like a release.

The oldest commit is `0.0.0.0`. Every later commit applies its own rule to the
version of the commit before it:

| Change type | Rule | Example |
| --- | --- | --- |
| `breaking` | `MAJOR + 1`, rest reset | `0.1.0.1` → `1.0.0.0` |
| `api` | `MINOR + 1`, rest reset | `0.1.0.1` → `0.2.0.0` |
| `fix` | `PATCH + 1`, build reset | `0.1.0.1` → `0.1.1.0` |
| `debug` | `BUILD + 1` | `0.1.0.1` → `0.1.0.2` |
| `chore` | `BUILD + 1` | `0.1.0.1` → `0.1.0.2` |

Aliases are accepted so you can type what feels natural:

| Type | Also accepted as |
| --- | --- |
| `breaking` | `major`, `break` |
| `api` | `feat`, `feature`, `minor` |
| `fix` | `bug`, `bugfix`, `hotfix`, `patch` |
| `debug` | — |
| `chore` | `docs`, `doc`, `refactor`, `test`, `ci`, `build`, `style` |

## What is stored where

| Data | Lives in | Tracked by git? |
| --- | --- | --- |
| Change type per commit | `.git/vcalc/types/<full-sha>` | **no**, inside `.git` |
| Report of the last run | `.git/vcalc/list.log` | **no**, overwritten each run |
| Version of the last run | `.git/vcalc/v` | **no**, overwritten each run |
| Exported version | the file `vcalc write` created, `VERSION` by default | your call |
| Version of each commit | nothing | recomputed on every run |
| Baseline, configuration, tags | nothing | — none are needed |

That one directory is the entire state. The cache is one file per commit, named
after the full sha, containing a single word — which keeps it merge friendly if
you ever sync it between machines. It can be deleted at any time: you only lose
the answers, never the versions themselves, because they are recomputed from
history.

## Versioning vcalc itself

This repository is its own first customer. `VERSION` here is produced by
`vcalc write`, and the same file is compiled into the binary through `go:embed`,
so `vcalc version` reports the version vcalc computed for vcalc.

The loop is:

```bash
vcalc list      # compute, answering any new commits
vcalc write     # VERSION now holds the current version
go build ...    # the new number is now inside the binary
```

That is also why `VERSION` is committed: it is the release number of the tool,
not a cache.

## Caveats

- **Rewriting history costs answers.** `rebase`, `commit --amend` and
  `cherry-pick` produce new shas, so those commits are treated as new and asked
  about again.
- **Inserting a commit shifts everything after it.** Versions are a fold over
  history, so a commit added in the middle moves every later version up one step.
  Do not rewrite history inside a range you have already released.
- The report covers commits reachable from `HEAD` only. Branches are measured
  separately, each against its own history.
- Classification is required for every commit except the oldest. There is no
  "skip" answer by design — a silently guessed type is worse than a slow run.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | success |
| `1` | runtime failure (not a git repository, no commits, …) |
| `2` | usage error (unknown command, unexpected argument, bad flag) |

## Roadmap

- `show` — print the version of `HEAD` alone, one line, for build scripts
- tag support — treat `v1.2.3` tags as an additional anchor, with `--tag-pattern`
- range and branch filtering instead of the whole of `HEAD`
- `export` / `import` — move the local cache between machines
- `--json` output

## License

MIT. See [LICENSE](LICENSE).