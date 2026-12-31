# TextForge Smith

`txfs` é o gerenciador de pipelines do [TextForge](https://crates.io/crates/textforge). Ele baixa pipelines do [índice](https://github.com/redlintles/textforge-smith-index), resolve as dependências entre eles, executa-os no modo de leitura certo e publica os seus.

## Instalação

Você precisa do Go 1.27.5 ou mais novo e, para `exec` e `upload`, do binário do TextForge:

```sh
cargo install textforge --features cli
```

A partir de uma cópia deste repositório:

```sh
go install ./cmd/txfs
```

O binário vai para a pasta `bin` do `go env GOPATH`, que precisa estar no seu `PATH`.

## Começo rápido

```sh
txfs list --remote                     # o que existe no índice
txfs info demo_slug                    # detalhes, com o modo de leitura
echo "banana" | txfs exec -p demo_slug # baixa, se preciso, e executa
```

## Comandos

| Comando | O que faz |
|---|---|
| `txfs init` | Cria o `txfs.toml` e a pasta `pipelines` na pasta atual. É opcional: `download` e `exec` também os criam. |
| `txfs download nome[@versão]...` | Baixa pipelines e dependências e os anota no `txfs.toml`. `--text` traz também o `pipeline.tft`. |
| `txfs install` | Refaz a pasta `pipelines` a partir do `txfs.toml` e do `txfs.lock` e confere o resultado. |
| `txfs check` | Confere os arquivos instalados, sem rede e sem alterar nada. |
| `txfs update [nome...]` | Troca as versões travadas pelas mais novas que o `txfs.toml` aceita. |
| `txfs remove nome...` | Remove pipelines e as dependências que sobraram sem uso. |
| `txfs purge` | Apaga o `txfs.toml`, o `txfs.lock` e a pasta `pipelines`, depois de confirmar. |
| `txfs list [--remote]` | Lista os instalados ou os do índice. |
| `txfs info nome[@versão]` | Mostra o `meta.toml` de um pipeline do índice, com as limitações. `--readme` mostra o README dele. |
| `txfs exec -p nome[@versão] [-f arquivo] [-o saída]` | Executa um pipeline com o `txf`, baixando-o antes se faltar. |
| `txfs upload pasta [--dry-run]` | Confere um pipeline, abre um pull request no índice e mostra o link. |

`txfs help` lista os comandos. Para ver a ajuda de um deles, com opções e exemplos, use qualquer uma destas formas:

```sh
txfs exec help
txfs exec --help
txfs help exec
```

### Executar

Sem `-f`, `exec` lê a entrada padrão; sem `-o`, escreve na saída padrão. O que vier depois de `--` vai direto para o `txf`:

```sh
txfs exec -p demo_slug -f entrada.txt -o saida.txt
echo "banana" | txfs exec -p demo_slug
txfs exec -p demo_slug -f entrada.txt -- --debug
```

O nome também pode vir sem `-p` (`txfs exec demo_slug`), e `-i` é o mesmo que `-f`. Atenção: no `txf`, `-f` é o pipeline; no `txfs`, é o arquivo de entrada.

O modo de leitura vem do `meta.toml`. Trocá-lo com `--read-mode` funciona, mas mostra um aviso. O código de saída é o do `txf`; erros do próprio `txfs` usam o código 1.

### Limitações

Cada pipeline declara o que não faz. O `txfs` mostra esses avisos em `info`, em `download`, em `update` e a cada `exec`:

```text
limitações de demo_slug 0.1.2:
  - junta tudo numa linha só: quebras de linha e espaços repetidos viram um espaço
```

Em `exec`, `download` e `update` eles saem no stderr, então não se misturam ao resultado. Em scripts, `txfs exec -q` os esconde. A explicação completa fica no `README.md` do pipeline, baixado junto com ele e visível com `txfs info <nome> --readme`.

> Um pipeline pode ler e gravar arquivos no seu computador (`wtf`, `apf`, `ppf`, `inf`). Antes de executar um de alguém que você não conhece, baixe-o com `--text` e leia o `pipeline.tft`.

### Refazer e conferir

Ao clonar um projeto que já tem `txfs.toml` e `txfs.lock`, rode `txfs install`: ele baixa as mesmas versões e confere o sha256 de cada arquivo. `txfs check` só confere e termina com código 1 se achar um problema, o que serve para scripts e CI.

### Apagar tudo

`txfs purge` lista o que vai apagar e pede confirmação (`--yes` a dispensa). Se houver em `pipelines` arquivos criados ou alterados por você, ele para e os mostra; `--force` os apaga também. Não dá para desfazer.

### Publicar

```sh
txfs upload meu_pipeline --dry-run  # só confere
txfs upload meu_pipeline            # confere e abre o pull request
```

Todo pipeline entra no índice por pull request. O `upload` só abre o pull request e mostra o link; a versão fica disponível depois que ele for revisado e aceito.

O formato da pasta e tudo o que é conferido estão em [docs/formato.md](docs/formato.md). O token do GitHub vem de `GITHUB_TOKEN`, de `GH_TOKEN` ou do `gh auth login`.

## Arquivos do projeto

O `txfs` trabalha sempre na pasta em que foi chamado:

```text
txfs.toml       o que você pediu, como um package.json
txfs.lock       as versões exatas escolhidas, com commit e sha256
pipelines/      os arquivos baixados
```

```toml
[pipelines.demo_slug]
version = "^0.1.0"
text = true          # opcional: baixar também o pipeline.tft
```

| `version` | Aceita |
|---|---|
| `0.1.0` | só essa versão |
| `^0.1.0` | de 0.1.0 até antes de 0.2.0 |
| `^1.2.0` | de 1.2.0 até antes de 2.0.0 |
| `~1.2.0` | de 1.2.0 até antes de 1.3.0 |
| `*` | qualquer uma |

Guarde `txfs.toml` e `txfs.lock` no git. A pasta `pipelines` pode ficar de fora: `txfs install` a refaz igual. O `txfs` regrava o `txfs.toml` a cada mudança, e comentários seus nele se perdem.

O `txfs` não sobrescreve nem apaga um pipeline que você criou ou alterou dentro de `pipelines`, a menos que receba `--force`.

## Variáveis de ambiente

| Variável | Uso |
|---|---|
| `GITHUB_TOKEN`, `GH_TOKEN` | Publicar. Para baixar é opcional e aumenta o limite de requisições do GitHub, que sem token é de 60 por hora. |
| `TXFS_TXF` | Caminho de um `txf` fora do `PATH`. |

O `txfs` não lê arquivos `.env`.

## Desenvolvimento

```sh
go test ./...   # os testes que executam pipelines são pulados sem o txf
go vet ./...
```

[docs/arquitetura.md](docs/arquitetura.md) explica como o código se divide e o porquê de cada decisão. As mudanças de cada versão estão no [CHANGELOG.md](CHANGELOG.md).
