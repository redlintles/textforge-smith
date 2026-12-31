# Arquitetura

Este documento explica como o código se divide, por que cada decisão foi tomada e que ideias de Go aparecem em cada parte.

## Os pacotes

```text
cmd/txfs/            main: liga tudo e define o código de saída
cmd/                 um arquivo por subcomando do Cobra
internal/pipeline/   meta.toml, read_mode e leitura dos ppjn
internal/index/      API do GitHub: ler o índice e abrir pull requests
internal/project/    txfs.toml, txfs.lock, dependências e pasta pipelines
internal/txf/        executar o binário do TextForge
internal/publish/    conferir um pipeline antes do upload
internal/indextest/  índice falso, só para os testes
```

As dependências vão num sentido só: `cmd` conhece todos, e `pipeline` não conhece ninguém. O Go recusa importações circulares, então essa ordem precisa existir.

O compilador só deixa importar um pacote de `internal/` de dentro deste módulo. Podemos mudar tudo ali sem quebrar o código de outra pessoa.

`main` fica em `cmd/txfs/` porque o `go install` dá ao binário o nome da pasta.

## Decisões

### Versões antigas vêm do histórico do git

O índice tem uma pasta por pipeline, com uma versão só. Em vez de criar subpastas por versão, `index.Client.Find` percorre os commits que mexeram na pasta, do mais novo ao mais antigo, e para no primeiro que serve. A versão atual é testada antes, então o caso comum não consulta o histórico.

O custo é uma requisição por commit visitado quando se pede uma versão antiga.

### O txfs.lock guarda o commit e os hashes

O `txfs.toml` diz o que é aceito (`^0.1.0`), e o `txfs.lock`, o que foi escolhido. Com o commit, qualquer máquina baixa os mesmos bytes, e o sha256 confere isso. Se tudo já está no disco, `txfs install` nem usa a rede.

`txfs check` aproveita a mesma resolução com um `Source` que sempre falha (`offline`, em `check.go`). Se ela precisar do índice, é porque o lock não atende mais ao `txfs.toml`.

### Uma versão por nome

O npm pode instalar duas versões do mesmo pacote. Aqui não dá: `ppjn ../base/pipeline.tfb` aponta para uma pasta fixa. Se `x` quer `base ^1` e `y` quer `base ^2`, a resposta certa é um erro que diga quem pediu o quê.

`project.resolve` repete rodadas: escolhe versões, vê que dependências elas trazem e escolhe de novo, até nada mudar. Ele não tenta versões antigas de `x` para escapar de um conflito. Isso deixaria o algoritmo bem mais complexo, e fixar uma versão no `txfs.toml` resolve.

### Baixar tudo, depois gravar

`Project.sync` põe todos os arquivos na memória antes de tocar no disco. Cada arquivo é gravado com outro nome e renomeado (`writeAtomic`), então ninguém vê um arquivo pela metade.

### O que é seu não se apaga sem --force

O sha256 do lock diz se um arquivo ainda é o que o `txfs` instalou. `install`, `update`, `remove` e `purge` param diante de um que não seja, porque você pode estar escrevendo um pipeline ali. O `purge` ainda pede confirmação, por ser o único que apaga também o `txfs.toml`.

### Limitações no meta.toml, explicação no README

O `txfs` precisa mostrar as limitações sem adivinhar onde elas estão num texto livre, então elas são uma lista no `meta.toml`. O README fica para pessoas. Um campo ausente (`nil`) é diferente de uma lista vazia (`[]`): o `upload` recusa o primeiro, para que o autor pense no assunto.

Esses textos vêm de outras pessoas, então `printable` tira os caracteres de controle antes de mostrá-los no terminal.

### Upload por pull request

O upload nunca escreve direto na `main` do índice, nem para quem tem permissão. O commit é montado pela API de dados do git (blob, árvore, commit, branch), sem clonar o repositório.

## Ideias de Go para reparar

**Interfaces pequenas, definidas por quem usa.** `project.Source` tem só os dois métodos de que o pacote precisa. `*index.Client` a satisfaz sem declarar nada.

**Erros são valores.** `fmt.Errorf("...: %w", err)` acrescenta contexto e guarda o erro original. Quem chama usa `errors.Is` para um erro conhecido (`index.ErrNotFound`) e `errors.As` para um tipo com dados (`txf.ExitError`, que leva o código de saída). `errors.Join` mostra vários problemas de uma vez.

**`context.Context` é o primeiro parâmetro.** `main` cria um que é cancelado no Ctrl-C, e ele chega até cada requisição HTTP.

**`defer` solta recursos.** `defer resp.Body.Close()` fica logo depois da checagem do erro, na mesma função que lê o corpo. No rascunho, `DoHttpGetRequest` fechava o corpo e devolvia a resposta, e quem tentasse lê-la encontraria o corpo já fechado.

**`io.Reader` e `io.Writer`.** `exec` liga a entrada e a saída direto ao `txf`, sem carregar o arquivo. Nos testes, as mesmas funções recebem um `bytes.Buffer`.

**Mapas não têm ordem.** Onde a ordem importa, o código usa `slices.Sorted(maps.Keys(m))`.

**Funções no lugar de variáveis globais.** `newDownloadCmd(client)` devolve um comando novo, com as flags em variáveis locais. Cada teste monta a sua árvore, com um cliente falso.

## Por onde começar a ler

1. `cmd/init.go`: o menor comando.
2. `internal/pipeline/readmode.go` e o teste dele.
3. `cmd/download.go`, depois `Project.Add` e `Project.sync`.
4. `internal/project/resolve.go`, a parte mais difícil.

O teste `TestUploadThenExec`, em `cmd/cmd_test.go`, percorre tudo: publica dois pipelines, um usando o outro, baixa e executa.
