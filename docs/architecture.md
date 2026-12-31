# Architecture

This document explains how the code is divided, why each decision was made and which Go ideas show up in each part.

## Packages

```text
cmd/txfs/            main: connects everything and sets the exit status
cmd/                 one file per Cobra subcommand
internal/pipeline/   meta.toml, read_mode and the ppjn scanner
internal/index/      GitHub API: reading the index and opening pull requests
internal/project/    txfs.toml, txfs.lock, dependencies and the pipelines folder
internal/txf/        running the TextForge binary
internal/publish/    checking a pipeline before the upload
internal/indextest/  a fake index, only for tests
```

Imports go one way: `cmd` knows all the others, and `pipeline` knows none. Go rejects circular imports, so this order has to exist.

The compiler only lets code inside this module import a package from `internal/`. We can change anything there without breaking someone else's code.

`main` lives in `cmd/txfs/` because `go install` names the binary after the folder.

## Decisions

### Old versions come from the git history

The index has one folder per pipeline, holding a single version. Instead of creating a subfolder per version, `index.Client.Find` walks the commits that touched the folder, newest first, and stops at the first one that fits. The current version is tried before that, so the common case never reads the history.

The cost is one request per commit visited when an old version is requested.

### txfs.lock stores the commit and the hashes

`txfs.toml` says what is accepted (`^0.1.0`), and `txfs.lock` says what was chosen. With the commit, any machine downloads the same bytes, and the sha256 verifies it. If everything is already on disk, `txfs install` does not even use the network.

`txfs check` reuses the same resolution with a `Source` that always fails (`offline`, in `check.go`). If the resolution needs the index, the lock no longer satisfies `txfs.toml`.

### One version per name

npm can install two versions of the same package. That is impossible here: `ppjn ../base/pipeline.tfb` points to a fixed folder. If `x` wants `base ^1` and `y` wants `base ^2`, the right answer is an error that says who asked for what.

`project.resolve` works in rounds: it picks versions, sees which dependencies they bring and picks again, until nothing changes. It does not try older versions of `x` to escape a conflict. That would make the algorithm much more complex, and pinning a version in `txfs.toml` solves it.

### Download everything, then write

`Project.sync` holds all the files in memory before touching the disk. Each file is written under another name and then renamed (`writeAtomic`), so nobody ever sees half a file.

### What is yours is not deleted without --force

The sha256 in the lock tells whether a file is still the one `txfs` installed. `install`, `update`, `remove` and `purge` stop at one that is not, because you may be writing a pipeline there. `purge` also asks for confirmation, since it is the only one that deletes `txfs.toml` too.

### Limitations in meta.toml, explanation in the README

`txfs` must show the limitations without guessing where they are in free text, so they are a list in `meta.toml`. The README is for people. A missing field (`nil`) differs from an empty list (`[]`): `upload` rejects the former, so that the author thinks about it.

These texts come from other people, so `printable` drops control characters before showing them in the terminal.

### Uploads are pull requests

`upload` never writes directly to the index's `main`, not even for those who can. The commit is built through the git data API (blob, tree, commit, branch), without cloning the repository.

## Go ideas worth noticing

**Small interfaces, defined by whoever uses them.** `project.Source` has only the two methods the package needs. `*index.Client` satisfies it without declaring anything.

**Errors are values.** `fmt.Errorf("...: %w", err)` adds context and keeps the original error. Callers use `errors.Is` for a known error (`index.ErrNotFound`) and `errors.As` for a type that carries data (`txf.ExitError`, which holds the exit status). `errors.Join` reports several problems at once.

**`context.Context` is the first parameter.** `main` creates one that is cancelled on Ctrl-C, and it reaches every HTTP request.

**`defer` releases resources.** `defer resp.Body.Close()` comes right after the error check, in the same function that reads the body. In the first draft, `DoHttpGetRequest` closed the body and returned the response, so anyone trying to read it would find it already closed.

**`io.Reader` and `io.Writer`.** `exec` connects input and output straight to `txf`, without loading the file. In tests, the same functions receive a `bytes.Buffer`.

**Maps have no order.** Where order matters, the code uses `slices.Sorted(maps.Keys(m))`.

**Functions instead of global variables.** `newDownloadCmd(client)` returns a new command, with its flags in local variables. Each test builds its own tree, with a fake client.

## Where to start reading

1. `cmd/init.go`: the smallest command.
2. `internal/pipeline/readmode.go` and its test.
3. `cmd/download.go`, then `Project.Add` and `Project.sync`.
4. `internal/project/resolve.go`, the hardest part.

The test `TestUploadThenExec`, in `cmd/cmd_test.go`, goes through everything: it publishes two pipelines, one using the other, downloads them and runs them.
