// Comando games: o menu e os jogos de terminal do games-cli.
//
//	games                      menu próprio (TUI, sem fzf)
//	games <nome>               joga
//	games list                 nome<TAB>descrição, um jogo por linha
//	games size <nome> <C> <L>  colunas e linhas que o jogo usa num terminal CxL
//	games scores [jogo]        top 10 de cada jogo (ou de um)
//	games backup [arquivo]     backup do banco e da config
//	games restore <arquivo> [--merge] [--force]
//	games --version            versão
//	games -h                   ajuda
//
// Contrato com quem abre os jogos de fora: `games list`, `games size` e
// `games <nome>`. Este programa nunca descobre nem chama quem o abriu.
//
// Ambiente: GAMES_CLI_CONF sobrepõe o diretório da config; GAMES_CLI_DB, o banco.
// Saída: 0 ok, 1 erro, 2 uso errado ou jogo desconhecido, 128+n se um sinal n
// encerrou o jogo.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/gdamore/tcell/v3"
	"golang.org/x/term"
)

// version é preenchida no release com -ldflags "-X main.version=...".
var version = "dev"

const help = `uso: games [comando]

  games                      menu
  games <nome>               joga (veja ` + "`games list`" + `)
  games list                 jogos: nome<TAB>descrição
  games size <nome> <colunas> <linhas>
                             colunas e linhas que o jogo usa nesse terminal
  games scores [jogo]        recordes (top 10)
  games backup [arquivo]     backup do banco de recordes e da config
  games restore <arquivo> [--merge] [--force]
                             restaura um backup; --merge junta as partidas
                             ao banco atual; --force sobrescreve os .yaml
  games --version            versão
  games -h                   esta ajuda
`

// app é o que os comandos usam do mundo de fora. Os testes trocam o terminal.
type app struct {
	ctx        context.Context
	signalCode func() int // 128+n do sinal que cancelou ctx
	stdout     io.Writer
	stderr     io.Writer
	games      registry
	isTTY      func() bool
	openScreen func() (tcell.Screen, error)

	warnings []string // avisos de dentro do jogo, impressos depois de fechar a tela
	outErr   error    // o primeiro erro ao escrever no stdout
}

func main() {
	ctx, signalCode := notifySignals()
	application := &app{
		ctx: ctx, signalCode: signalCode,
		stdout: os.Stdout, stderr: os.Stderr,
		games:      newRegistry(builtinGames()...),
		isTTY:      stdinAndStdoutAreTerminals,
		openScreen: openScreen,
	}
	os.Exit(application.run(os.Args[1:]))
}

// notifySignals cancela o contexto no primeiro SIGINT, SIGTERM ou SIGHUP e guarda
// qual foi. A captura nunca é desfeita: depois do ponto sem volta de um restore, o
// sinal não derruba o processo no meio da troca dos arquivos.
func notifySignals() (context.Context, func() int) {
	ctx, cancel := context.WithCancel(context.Background())
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	var first atomic.Int32
	go func() {
		for sig := range signals {
			if number, ok := sig.(syscall.Signal); ok && first.CompareAndSwap(0, int32(number)) {
				cancel()
			}
		}
	}()
	return ctx, func() int { return 128 + int(first.Load()) }
}

func stdinAndStdoutAreTerminals() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// screenOptions vale para a tela real e para a dos testes: o tcell descarta os
// caracteres de controle do texto desenhado.
var screenOptions = []tcell.TerminfoScreenOption{tcell.OptSanitizeContent(true)}

func openScreen() (tcell.Screen, error) {
	screen, err := tcell.NewScreen(screenOptions...)
	if err != nil {
		return nil, err
	}
	if err := start(screen); err != nil {
		return nil, err
	}
	return screen, nil
}

// start põe a tela em modo de jogo. O foco precisa estar ligado: a pausa
// quando o terminal perde o foco (ao trocar de janela, por exemplo) depende dele.
func start(screen tcell.Screen) error {
	if err := screen.Init(); err != nil {
		return err
	}
	screen.EnableFocus()
	screen.EnablePaste() // o typer descarta o que for colado
	return nil
}

// out escreve no stdout e guarda o primeiro erro: run o devolve como falha, e
// uma saída truncada (disco cheio) não sai com 0.
func (a *app) out(text string) {
	if _, err := io.WriteString(a.stdout, text); err != nil && a.outErr == nil {
		a.outErr = err
	}
}

// unsafeInMessage são os caracteres de controle fora TAB e quebra de linha.
var unsafeInMessage = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f-\x9f]+`)

// say escreve uma mensagem do games no stderr. Os erros citam texto de fora
// (um backup, o banco, a config): nada de escape no terminal.
func (a *app) say(format string, args ...any) {
	message := unsafeInMessage.ReplaceAllString(fmt.Sprintf(format, args...), " ")
	_, _ = io.WriteString(a.stderr, "games: "+message+"\n")
}

// fail escreve o erro no stderr e devolve o código de saída.
func (a *app) fail(code int, format string, args ...any) int {
	a.say(format, args...)
	return code
}

func (a *app) unknownGame(name string) int {
	return a.fail(2, "jogo desconhecido: %s (veja `games list`)", name)
}

func (a *app) run(args []string) (code int) {
	defer func() {
		if a.outErr != nil && code == 0 {
			code = a.fail(1, "erro ao escrever a saída: %v", a.outErr)
		}
	}()
	if len(args) == 0 {
		return a.menu()
	}
	name, rest := args[0], args[1:]
	if command, ok := commands[name]; ok {
		return command(a, rest)
	}
	switch {
	case strings.HasPrefix(name, "-"):
		return a.fail(2, "opção desconhecida: %s\n%s", name, help)
	case len(rest) > 0:
		return a.fail(2, "uso: games <nome>")
	}
	return a.play(name)
}

// commands são os subcomandos do `games`. Um novo entra aqui, no texto de help
// e em reserved.
var commands = map[string]func(a *app, args []string) int{
	"-h":        (*app).showHelp,
	"--help":    (*app).showHelp,
	"help":      (*app).showHelp,
	"--version": (*app).showVersion,
	"list":      (*app).list,
	"size":      (*app).size,
	"scores":    (*app).scores,
	"backup":    (*app).backup,
	"restore":   (*app).restore,
}

func (a *app) showHelp([]string) int {
	a.out(help)
	return 0
}

func (a *app) showVersion(args []string) int {
	if len(args) > 0 {
		return a.fail(2, "uso: games --version")
	}
	a.out("games " + version + "\n")
	return 0
}

// list é o `games list`.
func (a *app) list(args []string) int {
	if len(args) > 0 {
		return a.fail(2, "uso: games list")
	}
	a.out(a.games.list())
	return 0
}
