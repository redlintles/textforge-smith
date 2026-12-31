# TextForge Smith

`txfs` is the pipeline manager for [TextForge](https://crates.io/crates/textforge). It downloads pipelines from the [index](https://github.com/redlintles/textforge-smith-index), resolves the dependencies between them, runs them in the right read mode and publishes yours.

## Installation

You need Go 1.27.5 or newer and, for `exec` and `upload`, the TextForge binary:

```sh
cargo install textforge --features cli
```

Then install `txfs`:

```sh
go install github.com/redlintles/textforge-smith/cmd/txfs@main
```

The binary goes to the `bin` folder of `go env GOPATH`, which must be in your `PATH`.

## Quick start

```sh
txfs list --remote                     # what the index has
txfs info demo_slug                    # details, with the read mode and limitations
echo "banana" | txfs exec -p demo_slug # downloads it if needed, and runs it
```

## Commands

| Command | What it does |
|---|---|
| `txfs init` | Creates `txfs.toml` and the `pipelines` folder in the current folder. Optional: `download` and `exec` also create them. |
| `txfs download name[@version]...` | Downloads pipelines and their dependencies and records them in `txfs.toml`. `--text` also brings `pipeline.tft`. |
| `txfs install` | Rebuilds the `pipelines` folder from `txfs.toml` and `txfs.lock` and checks the result. |
| `txfs check` | Checks the installed files, without using the network or changing anything. |
| `txfs update [name...]` | Replaces the locked versions with the newest ones `txfs.toml` accepts. |
| `txfs remove name...` | Removes pipelines and the dependencies left unused. |
| `txfs purge` | Deletes `txfs.toml`, `txfs.lock` and the `pipelines` folder, after confirmation. |
| `txfs list [--remote]` | Lists the installed pipelines or those in the index. |
| `txfs info name[@version]` | Shows the `meta.toml` of a pipeline in the index, with its limitations. `--readme` shows its README. |
| `txfs exec -p name[@version] [-f file] [-o output]` | Runs a pipeline with `txf`, downloading it first if missing. |
| `txfs upload folder [--dry-run]` | Checks a pipeline, opens a pull request in the index and prints the link. |

`txfs help` lists the commands. For the options and examples of one of them, use any of these:

```sh
txfs exec help
txfs exec --help
txfs help exec
```

### Running

Without `-f`, `exec` reads standard input; without `-o`, it writes to standard output. Whatever comes after `--` goes straight to `txf`:

```sh
txfs exec -p demo_slug -f input.txt -o output.txt
echo "banana" | txfs exec -p demo_slug
txfs exec -p demo_slug -f input.txt -- --debug
```

The name also works without `-p` (`txfs exec demo_slug`), and `-i` is the same as `-f`. Note that in `txf`, `-f` is the pipeline; in `txfs`, it is the input file.

The read mode comes from `meta.toml`. Overriding it with `--read-mode` works, but prints a warning. The exit status is the one `txf` returns; errors from `txfs` itself use status 1.

### Limitations

Each pipeline declares what it does not do. `txfs` shows these warnings in `info`, `download`, `update` and on every `exec`:

```text
limitations of demo_slug 0.1.3:
  - joins everything into one line: line breaks and repeated spaces become one space
```

In `exec`, `download` and `update` they go to stderr, so they never mix with the result. In scripts, `txfs exec -q` hides them. The full explanation is in the pipeline's `README.md`, downloaded with it and shown by `txfs info <name> --readme`.

> A pipeline can read and write files on your computer (`wtf`, `apf`, `ppf`, `inf`). Before running one from someone you do not know, download it with `--text` and read its `pipeline.tft`.

### Rebuilding and checking

After cloning a project that already has `txfs.toml` and `txfs.lock`, run `txfs install`: it downloads the same versions and checks the sha256 of every file. `txfs check` only checks, and exits with status 1 if it finds a problem, which suits scripts and CI.

### Deleting everything

`txfs purge` lists what it will delete and asks for confirmation (`--yes` skips it). If `pipelines` contains files you created or changed, it stops and lists them; `--force` deletes them too. It cannot be undone.

### Publishing

```sh
txfs upload my_pipeline --dry-run  # only checks
txfs upload my_pipeline            # checks and opens the pull request
```

Every pipeline enters the index through a pull request. `upload` only opens it and prints the link; the version is available after the pull request is reviewed and merged.

The folder format and everything that is checked are in [docs/format.md](docs/format.md). The GitHub token comes from `GITHUB_TOKEN`, `GH_TOKEN` or `gh auth login`.

## Project files

`txfs` always works in the folder where it was called:

```text
txfs.toml       what you asked for, like a package.json
txfs.lock       the exact versions chosen, with commit and sha256
pipelines/      the downloaded files
```

```toml
[pipelines.demo_slug]
version = "^0.1.0"
text = true          # optional: also download pipeline.tft
```

| `version` | Accepts |
|---|---|
| `0.1.0` | only that version |
| `^0.1.0` | from 0.1.0 up to, but not including, 0.2.0 |
| `^1.2.0` | from 1.2.0 up to, but not including, 2.0.0 |
| `~1.2.0` | from 1.2.0 up to, but not including, 1.3.0 |
| `*` | any |

Commit `txfs.toml` and `txfs.lock`. The `pipelines` folder can stay out of git: `txfs install` rebuilds it identically. `txfs` rewrites `txfs.toml` on every change, so your comments in it are lost.

`txfs` does not overwrite or delete a pipeline you created or changed inside `pipelines` unless you pass `--force`.

## Environment variables

| Variable | Use |
|---|---|
| `GITHUB_TOKEN`, `GH_TOKEN` | Publishing. Optional for downloads, where it raises GitHub's rate limit, which is 60 requests per hour without a token. |
| `TXFS_TXF` | Path of a `txf` outside the `PATH`. |

`txfs` does not read `.env` files.

## Development

```sh
go test ./...   # tests that run pipelines are skipped without txf
go vet ./...
```

[docs/architecture.md](docs/architecture.md) explains how the code is divided and why each decision was made. The changes in each version are in [CHANGELOG.md](CHANGELOG.md).
