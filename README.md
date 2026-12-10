# games-cli

Jogos de terminal para passar o tempo enquanto outra coisa roda (um build, um
agente). Um binário só, sem dependências, para macOS e Linux (amd64 e arm64).

```bash
curl -fsSL https://raw.githubusercontent.com/hatus/games-cli/main/install.sh | bash
games snake      # joga a cobrinha
```

O instalador baixa o último release, confere o sha256, instala em
`~/.local/bin/games` (coloque essa pasta no `PATH`) e cria as configs em
`~/.config/games-cli/`. Ele nunca sobrescreve um arquivo que não seja do
games-cli. Para atualizar, rode a mesma linha de novo: a config que você
editou fica como está. Para instalar uma versão específica:
`curl -fsSL <url do install.sh> | GAMES_CLI_VERSION=0.1.0 bash`.

Para desinstalar: `rm ~/.local/bin/games`. Config e recordes ficam em
`~/.config/games-cli/` e `~/.local/share/games-cli/`; apague se quiser.

## Comandos

| Comando | O que faz |
|---|---|
| `games` | menu para escolher o jogo |
| `games <nome>` | joga (`games snake`) |
| `games list` | jogos, um por linha: `nome<TAB>descrição` |
| `games size <nome> <colunas> <linhas>` | colunas e linhas que o jogo usa num terminal desse tamanho |
| `games scores [jogo]` | top 10 de cada jogo, ou de um |
| `games backup [arquivo]` | empacota recordes e config em `games-cli-backup-AAAAMMDD-HHMMSS.tar.gz` |
| `games restore <arquivo> [--merge] [--force]` | restaura um backup |
| `games -h` | ajuda |
| `games --version` | versão |

Código de saída: 0 ok, 1 erro, 2 uso errado ou jogo desconhecido.

## Cobrinha

Come as frutas e a cauda cresce. Bater na parede ou no próprio corpo acaba o
jogo; encher o tabuleiro é vitória.

A cada 10 frutas a cobrinha sobe de nível: anda um passo por segundo mais rápido
(de 8 até o teto de 15) e cada fruta passa a valer o número do nível (no nível 3,
3 pontos). No teto a velocidade para, mas o nível e o valor da fruta continuam
subindo.
Tudo ajustável em `snake.yaml` (`levels.fruits`, `levels.speed_step`,
`speed.start`, `speed.max`).

Ao comer uma fruta ou perder, o jogo reproduz um som do sistema no macOS e usa
o alerta do terminal em outros sistemas. Para silenciar, defina `sound: false`
em `snake.yaml`.

| Tecla | Ação |
|---|---|
| setas, WASD, hjkl | move |
| `p`, espaço | pausa / continua |
| `P` | só pausa |
| `r` | joga de novo (no fim de jogo) |
| `?`, `Esc` | abre / fecha os atalhos (`Esc` fecha) |
| `q` | sai (durante a partida, `Enter` confirma e grava os pontos, `Esc` cancela) |
| `Ctrl+C` | sai na hora (grava os pontos) |

O jogo pausa sozinho quando o terminal perde o foco (trocar de janela, ou o
detach do tmux) e volta com uma contagem de 3 segundos. Uma pausa feita com `p`
continua pausada quando o foco volta. Com `pause_on_focus_out: false` em
`games.yaml`, nem trocar de janela nem o detach do tmux pausam.

## Config

O `install.sh` cria `games.yaml` e `snake.yaml` em
`${XDG_CONFIG_HOME:-~/.config}/games-cli/`, a partir dos exemplos
`conf/*.yaml.example` (que também vêm no arquivo do release e documentam cada
chave). Os `.yaml` são seus. `games.yaml` vale para todos os jogos e
`<jogo>.yaml` o sobrepõe, chave por chave. Chave desconhecida ou valor inválido
volta ao padrão com um aviso, impresso ao sair do jogo.

## Recordes, backup e troca de máquina

As partidas ficam em `${XDG_DATA_HOME:-~/.local/share}/games-cli/scores.db`
(SQLite). Para levar para outra máquina:

```bash
games backup                      # na máquina antiga
games restore games-cli-backup-*.tar.gz            # na nova: troca o banco
games restore games-cli-backup-*.tar.gz --merge    # ou junta ao que já existe
```

O restore guarda o banco atual em `scores.db.bak-<data>` antes de mexer. Os
`.yaml` do backup só entram onde ainda não existem; `--force` os sobrescreve,
guardando um `.bak`. Feche os jogos pausados (`q`, `Enter`) antes do `games restore`: um
jogo aberto gravaria o recorde seguinte no banco antigo, que o restore trocou.

## Desenvolvimento

Precisa do Go (versão em `go.mod`).

```bash
go run ./cmd/games snake         # joga sem instalar
go vet ./... && golangci-lint run
go test -race ./...
bash scripts/test-install.sh     # testa o install.sh contra um release local
```

Ao rodar na mão, aponte `GAMES_CLI_CONF` e `GAMES_CLI_DB` para caminhos
temporários, para não mexer nos seus recordes.

Convenções para agentes e contribuidores: `AGENTS.md`.
