# Formato de um pipeline

Cada pipeline do índice é uma pasta com o nome dele:

```text
pipelines/<nome>/
  meta.toml       descrição, limitações e dependências
  README.md       explicação para quem vai usar
  pipeline.tft    a versão em texto
  pipeline.tfb    o bytecode, gerado pelo txfs upload
  tests.json      os testes
```

Para publicar, você escreve os outros quatro. O `pipeline.tfb` é sempre gerado de novo a partir do texto, para que os dois nunca discordem.

## meta.toml

```toml
name = "demo_slug"
version = "0.2.0"
author = "redlintles"
description = "A pipeline for demonstration of textforge smith"
min_version = "0.4.0"
read_mode = "all"
limitations = [
  "junta tudo numa linha só: quebras de linha e espaços repetidos viram um espaço",
]

[dependencies]
outro_pipeline = "^1.0.0"
```

| Campo | Regra |
|---|---|
| `name` | Letras minúsculas, números, `_` e `-`. `help` é reservado. É o nome usado em todos os comandos e o da pasta no índice. |
| `version` | Versão semântica completa, maior que a publicada. |
| `author`, `description` | Obrigatórios. |
| `min_version` | A versão mais antiga do TextForge que executa o pipeline. |
| `read_mode` | Como o texto deve ser entregue ao pipeline (abaixo). |
| `limitations` | Lista de avisos de uma linha sobre o que o pipeline não faz. Obrigatória, mas pode ser `[]`. |
| `[dependencies]` | Os pipelines usados por `ppjn` e as versões aceitas. Só é preciso se houver algum. |

### read_mode

| Valor | O pipeline roda |
|---|---|
| `all` | uma vez, com o arquivo inteiro |
| `line` | uma vez por linha, sem a quebra de linha |
| `chunk-N` | uma vez a cada N caracteres, como `chunk-4096` |

São os valores da opção `--read-mode` do `txf`. O modo muda o resultado: um `ate '!';` põe um `!` no fim do arquivo em `all`, e um em cada linha em `line`.

O `txfs` aceita baixar e executar pipelines antigos, sem `read_mode`. Nesse caso ele avisa e usa `all`. Também aceita os sem `limitations` ou sem `README.md`. Para publicar, os três são obrigatórios.

### limitations e README.md

Os dois avisam o usuário, de formas diferentes:

- `limitations` é curto e aparece a cada `txfs exec`. Ponha ali o que pode dar um resultado inesperado: "só reconhece datas no formato dd/mm/aaaa".
- `README.md` é a explicação completa: o que o pipeline faz, um exemplo de entrada e saída e os detalhes de cada limitação.

Se o pipeline usa outros por `ppjn`, inclua as limitações deles que também valem para o seu: o `exec` só mostra as do pipeline executado.

## Dependências e ppjn

O `ppjn` parte da pasta do arquivo que o contém. Como as pastas são vizinhas tanto no índice quanto na sua pasta `pipelines`, o caminho é o mesmo nos dois lugares:

```text
ppjn ../outro_pipeline/pipeline.tfb;
```

Só esse formato é aceito (ou com `pipeline.tft`), e `outro_pipeline` precisa estar em `[dependencies]`.

O bytecode **embute** os pipelines que usa, na versão que existia quando foi publicado. Então:

- o `pipeline.tfb` funciona sozinho, e uma versão nova da dependência só chega a ele quando você publica de novo;
- o `pipeline.tft` lê os vizinhos ao ser executado, nas versões que o `txfs` escolheu. É para ele, e para os pipelines que você escreve, que as dependências são baixadas.

## tests.json

```json
[
  { "start": "banana", "expected": "Banana — processed by TextForge!!" }
]
```

É preciso ao menos um teste. Cada `start` é executado no `read_mode` do pipeline, e o resultado precisa ser idêntico a `expected`, incluindo quebras de linha.

## O que o upload confere

1. Os campos do `meta.toml`, sem chaves desconhecidas, e se o `README.md` não está vazio.
2. Se cada `ppjn` aponta para um pipeline declarado.
3. Se a versão é maior que a do índice.
4. Se o `txf` instalado atende ao `min_version`.
5. Se o pipeline passa no `txf check` e compila, com as dependências baixadas do índice.
6. Se todos os testes passam no texto e no bytecode.

Só então o pull request é aberto e o link aparece no terminal. Pipelines novos e versões novas entram no índice só assim, e ficam disponíveis quando o pull request é revisado e aceito na `main`.

## Versões antigas

O índice mostra só a versão atual de cada pipeline. As anteriores continuam no histórico do git, e é lá que o `txfs` procura quando a atual não serve. Por isso:

- não reescreva o histórico da `main` do índice (`push --force`);
- aumente o `version` a cada mudança;
- publique uma versão por commit. Dois pull requests do mesmo pipeline juntados num só commit perdem a versão do meio.
