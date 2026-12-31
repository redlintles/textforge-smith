# Changelog

This project follows [semantic versioning](https://semver.org/).

## 0.1.0 (unreleased)

First complete version.

- Commands `init`, `download`, `install`, `check`, `update`, `remove`, `purge`, `list`, `info`, `exec` and `upload`.
- `txfs exec -p <pipeline> -f <file> -o <output>`, with the name also accepted without `-p`.
- `txfs <command> help` shows the help of that command, like `--help`.
- `txfs.toml` with the requested pipelines and `txfs.lock` with the exact versions.
- Dependencies between pipelines, declared in `[dependencies]` and checked against the `ppjn` instructions.
- `limitations` in `meta.toml` and a `README.md` per pipeline, required by `upload`. `info`, `download`, `update` and `exec` show the limitations; `exec -q` hides them.
- `read_mode` in `meta.toml`, used by `exec` and required by `upload`.
