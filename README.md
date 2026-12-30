<p align="center">
  <img src="docs/assets/snake.png" alt="Print da cobrinha do games-cli no terminal" width="49%">
  <img src="docs/assets/typer.png" alt="Print do teste de digitação do games-cli no terminal" width="49%">
</p>

<p align="center">
  <a href="https://github.com/hatus/games-cli/releases/latest"><img alt="release" src="https://img.shields.io/github/v/release/hatus/games-cli?style=for-the-badge&labelColor=1E1E2E&color=A6E3A1"></a>
  <a href="https://github.com/hatus/games-cli/actions/workflows/ci.yml"><img alt="ci" src="https://img.shields.io/github/actions/workflow/status/hatus/games-cli/ci.yml?style=for-the-badge&labelColor=1E1E2E&label=ci"></a>
  <a href="go.mod"><img alt="go" src="https://img.shields.io/github/go-mod/go-version/hatus/games-cli?style=for-the-badge&labelColor=1E1E2E&color=89DCEB"></a>
  <a href="LICENSE"><img alt="licença" src="https://img.shields.io/badge/licen%C3%A7a-MIT-F9E2AF?style=for-the-badge&labelColor=1E1E2E"></a>
</p>

<h3 align="center">Jogos de terminal para passar o tempo enquanto outra coisa roda.<br>Um binário só, sem dependências, para macOS e Linux.</h3>

<p align="center">
  <a href="#instalação">Instalação</a> ·
  <a href="#comandos">Comandos</a> ·
  <a href="#cobrinha">Cobrinha</a> ·
  <a href="#typer">Typer</a> ·
  <a href="#blocks">Blocks</a> ·
  <a href="#configuração">Configuração</a> ·
  <a href="#recordes-backup-e-troca-de-máquina">Recordes</a> ·
  <a href="#perguntas-frequentes">FAQ</a> ·
  <a href="#desenvolvimento">Desenvolvimento</a>
</p>

```bash
curl -fsSL https://raw.githubusercontent.com/hatus/games-cli/main/install.sh | bash
```

---

## Por quê

O build demora, o agente ainda está pensando, os testes rodam de novo. Abrir o
navegador nessa hora é perder o fio. O **games-cli** põe um jogo curto no mesmo
terminal: abre na hora, pausa sozinho quando você volta ao trabalho e guarda os
recordes.

### Destaques

- **Um binário, sem dependências.** macOS e Linux, amd64 e arm64. Instala sem
  `sudo` em `~/.local/bin`.
- **Pausa sozinho.** Trocou de janela, a cobrinha para. Na volta, uma contagem
  de 3 segundos antes de seguir. No typer, o teste é cancelado.
  O blocks é por turnos: espera por você.
- **Recordes que mudam de máquina.** Ficam em SQLite local, e `games backup` /
  `games restore --merge` levam tudo para outro computador.
- **Configuração dentro do jogo.** Na cobrinha, `c` abre o diálogo; no typer,
  as opções ficam na tela. No blocks, só há o som, no `blocks.yaml`. Só o que você mudou é gravado no YAML, e os
  comentários do arquivo ficam.
- **Instalador cuidadoso.** Confere o sha256, nunca sobrescreve um arquivo que
  não seja do games-cli nem a config que você editou.

---

## Instalação

```bash
# Último release
curl -fsSL https://raw.githubusercontent.com/hatus/games-cli/main/install.sh | bash

# Joga a cobrinha
games snake

# Testa a digitação
games typer

# Encaixa peças, sem pressa
games blocks
```

O instalador baixa o último release, confere o sha256, instala em
`~/.local/bin/games`, cria as configs em `~/.config/games-cli/`, copia os sons e
os avisos de licença de terceiros para `~/.local/share/games-cli/`.

> [!NOTE]
> Coloque `~/.local/bin` no `PATH` para chamar `games` de qualquer pasta.

<details>
<summary><b>Atualizar</b></summary>

Rode a mesma linha de novo. A config que você editou fica como está.

</details>

<details>
<summary><b>Instalar uma versão específica</b></summary>

```bash
curl -fsSL <url do install.sh> | GAMES_CLI_VERSION=0.1.0 bash
```

Releases antigos não trazem o `THIRD_PARTY_LICENSES`: a instalação segue igual,
sem copiá-lo. O de uma versão instalada antes continua no lugar.

</details>

<details>
<summary><b>Desinstalar</b></summary>

```bash
rm ~/.local/bin/games
```

Config fica em `~/.config/games-cli/`; recordes, sons e avisos de licença, em
`~/.local/share/games-cli/`. Apague se quiser.

Essas pastas seguem o XDG: `XDG_CONFIG_HOME` e `XDG_DATA_HOME` só valem se forem
caminhos absolutos; senão vale `$HOME`. Se você usava um valor relativo, os
arquivos antigos ficaram dentro da pasta de onde o programa era aberto: mova-os
para o novo lugar ou aponte a variável para aquela pasta com o caminho
absoluto.

</details>

---

## Comandos

| Comando | O que faz |
|---|---|
| `games` | menu para escolher o jogo |
| `games <nome>` | joga (`games snake`, `games typer`, `games blocks`) |
| `games list` | jogos, um por linha: `nome<TAB>descrição` |
| `games size <nome> <colunas> <linhas>` | colunas e linhas que o jogo usa num terminal desse tamanho |
| `games scores [jogo]` | top 10 de cada jogo, ou de um |
| `games backup [arquivo]` | empacota recordes e config em `games-cli-backup-AAAAMMDD-HHMMSS.tar.gz` |
| `games restore <arquivo> [--merge] [--force]` | restaura um backup |
| `games -h` | ajuda |
| `games --version` | versão |

Código de saída: `0` ok, `1` erro, `2` uso errado ou jogo desconhecido.

---

## Cobrinha

<p align="center">
  <img src="docs/assets/snake.gif" alt="A cobrinha do games-cli jogando no terminal" width="720">
</p>

Come as frutas e a cauda cresce. Bater na parede ou no próprio corpo acaba o
jogo; encher o tabuleiro é vitória.

A cada 10 frutas a cobrinha sobe de nível: anda um passo por segundo mais rápido
(de 8 até o teto de 15) e cada fruta passa a valer o número do nível (no nível 3,
3 pontos). No teto a velocidade para, mas o nível e o valor da fruta continuam
subindo. Tudo ajustável em `snake.yaml` (`levels.fruits`, `levels.speed_step`,
`speed.start`, `speed.max`).

O jogo toca um som ao comer uma fruta, ao subir de nível, ao bater o recorde e
ao perder; a fruta que muda o nível e a partida recorde tocam só o som próprio.
O som de comer sobe de tom a cada fruta e recomeça quando o nível muda.
Veja [Sons](#sons).

> [!TIP]
> Para silenciar, defina `sound: false` em `snake.yaml`, ou desmarque o som no
> diálogo de configurações (`c`).

### Teclas

| Tecla | Ação |
|---|---|
| setas, WASD, hjkl | move |
| `p`, espaço | pausa / continua |
| `P` | só pausa |
| `r` | joga de novo (no fim de jogo) |
| `?`, `Esc` | abre / fecha os atalhos (`Esc` fecha) |
| `c` | abre as configurações |
| `q` | sai (durante a partida, `Enter` confirma e grava os pontos, `Esc` cancela) |
| `Ctrl+C` | sai na hora (grava os pontos) |

### Pausa automática

O jogo pausa sozinho quando o terminal perde o foco (ao trocar de janela, por
exemplo) e volta com uma contagem de 3 segundos. Uma pausa feita com `p`
continua pausada quando o foco volta. Com `pause_on_focus_out: false` em
`games.yaml`, perder o foco não pausa.

### Configurações no jogo

`c` abre o diálogo **Configurações** na partida ou no fim de jogo, com
tabuleiro, paredes, som e velocidade; o ajuste fino (`auto_width`, `levels`) só
no `snake.yaml`.

| Tecla | Ação |
|---|---|
| `↑` `↓` | escolhem o item |
| `←` `→` | mudam o valor |
| `PgUp` / `PgDn` | mudam de 10 em 10 |
| `Home` / `End` | vão ao limite |
| espaço | marca e desmarca |
| `Enter` | salva |
| `Esc`, `q` | descartam |

Só o que você mudou é gravado no `snake.yaml`, e os comentários do arquivo ficam.
O som vale na hora; o resto vale na próxima partida (`r` no fim de jogo, ou ao
abrir o jogo de novo).

---

## Sons

Os sons são do próprio games-cli e iguais no macOS e no Linux. O instalador os
grava em `~/.local/share/games-cli/sounds/` (ou em `$XDG_DATA_HOME`); para usar
outro diretório, defina `GAMES_CLI_SOUNDS` na instalação e no jogo.

No macOS quem toca é o `afplay`. No Linux, o primeiro instalado entre `pw-play`
(PipeWire), `paplay` (PulseAudio) e `aplay` (ALSA). Sem player, sem o arquivo ou se o
player falhar, o jogo usa o alerta do terminal.

O typer toca um som no fim do teste, ou outro quando o teste bate o recorde. Para
silenciar, defina `sound: false` em `typer.yaml`.

O blocks toca um som quando a peça encaixa, outro ao limpar linhas ou colunas, que
sobe de tom com a sequência, e outro no fim. Para silenciar, defina `sound: false` em `blocks.yaml`.

---

## Typer

<p align="center">
  <img src="docs/assets/typer.gif" alt="Um teste de digitação no games-cli, com o resultado e os recordes" width="720">
</p>

Teste de digitação em português ou inglês, por tempo (15, 30 ou 60 segundos) ou
por quantidade de palavras (10, 25 ou 50). As opções ficam no alto da tela e a
última escolha é gravada no `typer.yaml`.

O relógio começa na primeira letra. No fim aparecem as palavras por minuto
(**ppm**, 5 letras certas = 1 palavra), o ppm bruto, a precisão e as letras
certas, erradas, a mais e que faltaram. Cada combinação de idioma, modo e valor
tem o próprio recorde.

Cada recorde guarda ppm, ppm bruto, precisão, palavras e letras certas e erradas,
modo, data e duração. O `games scores typer` mostra o top 10.

| Tecla | Ação |
|---|---|
| `←` `→` | escolhem a opção (antes de começar) |
| `↑` `↓` | trocam o valor da opção |
| `Backspace`, `Ctrl+W` | apagam uma letra ou a palavra (não voltam à anterior) |
| `Tab` | outro texto (antes de começar, durante o teste ou no resultado) |
| `Ctrl+R` | abre os recordes da combinação escolhida (parado ou no resultado); `Esc` volta |
| `Enter` | no resultado, outro teste |
| `Esc` | cancela o teste ou volta do resultado; antes de começar, sai do jogo |
| `Ctrl+C` | sai na hora |

Perder o foco cancela o teste (a não ser com `pause_on_focus_out: false`), e o
que for colado não conta.

---

## Blocks

<p align="center">
  <img src="docs/assets/blocks.gif" alt="O blocks do games-cli: peças encaixadas no tabuleiro, linhas completas sumindo e o recorde" width="720">
</p>

Encaixe as três peças da rodada no tabuleiro de 8 por 8. Linhas e colunas
completas somem, e depois da terceira peça chegam outras três. As peças não giram,
e não há relógio: largue no meio e volte quando quiser. O jogo acaba quando nenhuma
das peças que restam cabe; toda rodada nova traz ao menos uma que cabe.

- Cada célula posicionada vale 1 ponto.
- Limpar 1, 2 ou 3 linhas ou colunas na mesma jogada vale 10, 30 ou 60 pontos, e
  assim por diante.
- Limpar em jogadas seguidas aumenta a sequência, que multiplica esses pontos.
  Uma jogada que não limpa nada a zera.

O `▒▒` mostra onde a peça vai cair, em vermelho se ela não cabe ali. Uma peça
apagada não cabe em lugar nenhum.

| Tecla | Ação |
|---|---|
| setas, WASD, hjkl | movem a peça |
| `1` `2` `3` | escolhem a peça |
| `Enter`, espaço | soltam a peça |
| `?`, `Esc` | abre / fecha os atalhos (`Esc` fecha) |
| `r` | joga de novo (no fim de jogo) |
| `q` | sai (durante a partida, `Enter` confirma e grava os pontos, `Esc` cancela) |
| `Ctrl+C` | sai na hora (grava os pontos) |

O tabuleiro acompanha a janela: usa o maior tamanho que cabe, em quatro escalas, e
muda na hora quando você redimensiona. O mínimo é um terminal de 48x11 ou de 28x17.

Sair encerra a partida: ela não é
guardada para depois. A duração gravada não conta o tempo sem foco (a não ser com
`pause_on_focus_out: false`).

---

## Configuração

O `install.sh` cria `games.yaml`, `snake.yaml`, `typer.yaml` e `blocks.yaml` em
`${XDG_CONFIG_HOME:-~/.config}/games-cli/`, a partir dos exemplos
`conf/*.yaml.example` (que também vêm no arquivo do release e documentam cada
chave). Os `.yaml` são seus.

Cada chave é resolvida nesta ordem, e a última que a define vence:

```text
┌──────────┐      ┌────────────┐      ┌─────────────┐
│  padrão  │ ───▶ │ games.yaml │ ───▶ │ <jogo>.yaml │
└──────────┘      └────────────┘      └─────────────┘
                   todos os jogos       só um jogo
```

Chave desconhecida ou valor inválido volta ao padrão com um aviso, impresso ao
sair do jogo.

---

## Recordes, backup e troca de máquina

As partidas ficam em `${XDG_DATA_HOME:-~/.local/share}/games-cli/scores.db`
(SQLite). Para levar para outra máquina:

```bash
# Na máquina antiga
games backup

# Na nova: troca o banco
games restore games-cli-backup-*.tar.gz

# Ou junta ao que já existe
games restore games-cli-backup-*.tar.gz --merge
```

O restore guarda o banco atual em `scores.db.bak-<data>` antes de mexer. Os
`.yaml` do backup só entram onde ainda não existem; `--force` os sobrescreve,
guardando um `.bak`.

### O que o restore aceita e protege

As partidas do backup são conferidas e copiadas para um banco novo; nada mais do
arquivo recebido chega ao seu. O restore responde `backup recusado`, sem mudar
nada, se o banco do backup:

- estiver corrompido ou não estiver em UTF-8;
- não tiver a tabela `scores` como o games-cli a cria: uma tabela comum, com as
  mesmas colunas, nenhuma gerada;
- tiver uma partida inválida, repetida, ou um valor que mudaria na cópia.

Um backup de versão mais nova do games-cli também é recusado, e um mais antigo é
migrado.

Arquivos novos com seus dados (o backup, os `.bak`, o banco e os `.yaml`) nascem
com modo `0600`. Os que já existem mantêm o modo. Se o nome `.bak-<data>`, o
`.bak-<data>-wal` ou o `.bak-<data>-journal` já estiver ocupado, a cópia vai para `.bak-<data>-2`, `-3`...,
e o arquivo que já existia fica como está.

`GAMES_CLI_DB` pode ser um link simbólico para um banco. Se o link não leva a um
arquivo, o restore para sem criar o alvo. Na substituição (sem `--merge`), se o
banco apontado não abre por estar ilegível ou ter uma versão incompatível, o
restore troca o próprio link por um arquivo comum, e o alvo fica onde estava.
Qualquer outra falha ao abrir (banco travado, falta de permissão, erro de disco)
interrompe o restore e mantém o link. Com `--merge`, toda falha de abertura
interrompe a junção e mantém o link.

O banco muda antes dos `.yaml`: se a config falhar, o banco já está restaurado e
a mensagem diz onde ficou o `.bak`.

> [!WARNING]
> Feche os jogos pausados (`q`, `Enter`) antes do `games restore`: um jogo
> aberto gravaria o recorde seguinte no banco antigo, que o restore trocou.

---

## Perguntas frequentes

<details>
<summary><b>Funciona no Windows?</b></summary>

Não. Os releases são para macOS e Linux, em amd64 e arm64.

</details>

<details>
<summary><b>Onde ficam a config e os recordes?</b></summary>

Config em `${XDG_CONFIG_HOME:-~/.config}/games-cli/` e recordes em
`${XDG_DATA_HOME:-~/.local/share}/games-cli/scores.db`.

</details>

<details>
<summary><b>Por que o jogo pausou sozinho?</b></summary>

O terminal perdeu o foco. Volte para a janela e a cobrinha segue depois de uma
contagem de 3 segundos (no typer, o teste é cancelado). Para desligar, use `pause_on_focus_out: false` em
`games.yaml`.

</details>

<details>
<summary><b>Atualizar apaga minha config?</b></summary>

Não. O instalador só cria os `.yaml` que ainda não existem. Os sons, que não são
config, são sobrescritos a cada instalação.

</details>

---

## Desenvolvimento

Precisa do Go (versão em `go.mod`).

```bash
make dev                         # menu sem instalar, com config e banco em .dev/
make dev ARGS=snake              # um jogo direto
make lint                        # go vet e golangci-lint
make test                        # go test -race
make sounds                      # regera os .wav de sounds/
make gif                         # regrava GIFs e prints do README (precisa de vhs e python3)
make gif GIFS=blocks             # só o de um jogo
bash scripts/test-install.sh     # testa o install.sh contra um release local
bash scripts/test-third-party-licenses.sh   # testa os avisos de licença
```

Fora do `make dev`, aponte `GAMES_CLI_CONF` e `GAMES_CLI_DB` para caminhos
temporários, para não mexer nos seus recordes, e `GAMES_CLI_SOUNDS=sounds` para
ouvir os sons do repositório.

Convenções para agentes e contribuidores: [`AGENTS.md`](AGENTS.md).

### Gates, pacotes e release

A CI roda em todo PR, em todo push na `main` e uma vez por semana, no Ubuntu e
no macOS: `go mod tidy -diff`, `go build`, `go vet`, `golangci-lint` (que também
cobra o `gofmt`), `go test -race`, os testes dos avisos de licença e do
instalador e, no Ubuntu, o `shellcheck` e os pacotes de teste. O `govulncheck`
roda à parte.

Para gerar e conferir os pacotes sem publicar nada:

```bash
goreleaser release --snapshot --clean   # os quatro pacotes em dist/
bash scripts/check-packages.sh          # confere o conteúdo de cada um
```

Cada pacote traz o binário, `LICENSE`, `README.md`, `THIRD_PARTY_LICENSES`, os
exemplos de config e os sons. O release é do
[release-please](https://github.com/googleapis/release-please): o merge do PR de
release cria a tag, e o GoReleaser compila essa tag, sem alterar `go.mod` nem
`go.sum`.

A CI e o release usam o GoReleaser `v2.20.7`; a CI usa o `golangci-lint`
`v2.15.0`. As GitHub Actions estão fixadas pelo SHA do commit, com a versão no
comentário.

### go-libs

A tela, o som, a configuração e os diretórios XDG vêm dos módulos
[`tui`](https://github.com/hatus/go-libs/tree/main/tui),
[`sound`](https://github.com/hatus/go-libs/tree/main/sound) e
[`config`](https://github.com/hatus/go-libs/tree/main/config) do `go-libs`,
nas versões fixadas em `go.mod`. O Dependabot abre o PR de atualização. Para
atualizar um deles à mão, rode
`go get github.com/hatus/go-libs/<módulo>@vX.Y.Z && go mod tidy`.

Para testar uma mudança local num módulo, crie um `go.work` na pasta que contém
os dois clones, fora dos repositórios (o app compila sem ele):

```bash
go work init ./go-libs/tui ./games-cli
```

Antes do PR, valide com a versão publicada (`GOWORK=off make lint test`). Não
use `replace` no `go.mod`.

---

## Agradecimentos

- [tcell](https://github.com/gdamore/tcell): a camada de terminal
- [modernc.org/sqlite](https://gitlab.com/cznic/sqlite): SQLite em Go puro, sem CGO
- [go.yaml.in/yaml](https://github.com/yaml/go-yaml): leitura e escrita do YAML, com os comentários
- [VHS](https://github.com/charmbracelet/vhs): a gravação dos GIFs e prints

## Licença

[MIT](LICENSE) © hatus

O binário inclui o Go e módulos de terceiros, cada um sob a própria licença. Os
textos vão no `THIRD_PARTY_LICENSES` de cada pacote, gerado no release por
[`scripts/third-party-licenses.sh`](scripts/third-party-licenses.sh).
