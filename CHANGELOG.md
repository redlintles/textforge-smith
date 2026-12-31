# Mudanças

O projeto segue o [versionamento semântico](https://semver.org/lang/pt-BR/).

## 0.1.0 (não publicada)

Primeira versão completa.

- Comandos `init`, `download`, `install`, `check`, `update`, `remove`, `purge`, `list`, `info`, `exec` e `upload`.
- `txfs exec -p <pipeline> -f <arquivo> -o <saída>`, com o nome também aceito sem `-p`.
- `txfs <comando> help` mostra a ajuda do comando, como `--help`.
- `txfs.toml` com os pipelines pedidos e `txfs.lock` com as versões exatas.
- Dependências entre pipelines, declaradas em `[dependencies]` e conferidas contra as instruções `ppjn`.
- Campo `limitations` no `meta.toml` e um `README.md` por pipeline, obrigatórios em `upload`. `info`, `download`, `update` e `exec` mostram as limitações; `exec -q` as esconde.
- Campo `read_mode` no `meta.toml`, usado por `exec` e obrigatório em `upload`.
