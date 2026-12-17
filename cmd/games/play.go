package main

import (
	"context"
	"strconv"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/sound"
	"github.com/hatus/games-cli/internal/ui"
)

// play é o `games <nome>`.
func (a *app) play(name string) int {
	found, ok := a.games.find(name)
	if !ok {
		return a.unknownGame(name)
	}
	return a.onScreen(func(screen tcell.Screen) {
		store := a.openStore()
		defer func() { _ = store.Close() }()
		a.playGame(found, store, screen)
	})
}

// size é o `games size <nome> <colunas> <linhas>`: imprime as colunas e linhas
// que o jogo usa num terminal desse tamanho, para quem o abre dimensionar a janela.
func (a *app) size(args []string) int {
	const usage = "uso: games size <nome> <colunas> <linhas>"
	if len(args) != 3 {
		return a.fail(2, usage)
	}
	found, ok := a.games.find(args[0])
	if !ok {
		return a.unknownGame(args[0])
	}
	cols, okCols := parseDimension(args[1])
	rows, okRows := parseDimension(args[2])
	if !okCols || !okRows {
		return a.fail(2, usage)
	}
	if found.Size != nil {
		cfg := a.loadConfig(found)
		a.flushWarnings()
		cols, rows = found.Size(cfg, cols, rows)
	}
	a.out(strconv.Itoa(cols) + " " + strconv.Itoa(rows) + "\n")
	return 0
}

// parseDimension lê um número de colunas ou linhas; false se não for positivo.
func parseDimension(text string) (int, bool) {
	number, err := strconv.Atoi(text)
	return number, err == nil && number > 0
}

// menu é o `games` sem argumentos: escolhe um jogo, joga, e volta ao menu.
func (a *app) menu() int {
	if len(a.games) == 0 {
		return a.fail(1, "nenhum jogo encontrado")
	}
	return a.onScreen(func(screen tcell.Screen) {
		store := a.openStore()
		defer func() { _ = store.Close() }()
		selected := 0
		for a.ctx.Err() == nil {
			var ok bool
			if selected, ok = choose(a.ctx, screen, "games", a.menuItems(store), selected); !ok {
				return
			}
			if a.playGame(a.games[selected], store, screen) {
				return // a tela fechou: o menu não teria de onde ler
			}
		}
	})
}

// menuItems põe o recorde antes da descrição: numa tela estreita o corte (…)
// pega a descrição.
func (a *app) menuItems(store *score.Store) []ui.Item {
	items := make([]ui.Item, len(a.games))
	for i, entry := range a.games {
		items[i] = ui.Item{Label: entry.Name, Detail: entry.Description}
		// sem recorde legível, o menu só não mostra o número
		if best, ok, err := store.Best(entry.Name); ok && err == nil {
			items[i].Detail = "recorde " + strconv.Itoa(best) + " · " + entry.Description
		}
	}
	return items
}

// onScreen abre o terminal em modo de jogo, roda action, e só então fecha a tela e
// escreve os avisos: com a tela aberta eles se perderiam. Fecha também se action
// entrar em pânico. Devolve o código de saída.
func (a *app) onScreen(action func(screen tcell.Screen)) int {
	if !a.isTTY() {
		return a.fail(1, "precisa de um terminal (tty)")
	}
	screen, err := a.openScreen()
	if err != nil {
		return a.fail(1, "não foi possível abrir o terminal: %v", err)
	}
	defer func() {
		screen.Fini()
		a.flushWarnings()
	}()
	action(screen)
	if a.ctx.Err() != nil {
		return a.signalCode()
	}
	return 0
}

func (a *app) warn(text string) { a.warnings = append(a.warnings, text) }

func (a *app) flushWarnings() {
	for _, text := range a.warnings {
		a.say("%s", text)
	}
	a.warnings = nil
}

// openStore abre o banco de recordes. Sem ele o jogo roda sem recordes, e o
// motivo vira aviso.
func (a *app) openStore() *score.Store {
	store, err := score.Open(score.DefaultPath())
	if err != nil {
		a.warn(err.Error())
		return nil
	}
	return store
}

// playGame joga uma partida; true se a tela fechou no meio dela.
func (a *app) playGame(selected game.Game, store *score.Store, screen tcell.Screen) (gone bool) {
	return selected.Play(a.ctx, screen, game.Env{
		Config: a.loadConfig(selected), Store: store, Warn: a.warn, SoundDir: sound.Dir(),
		SaveConfig: func(changes config.Values) error {
			return config.Save(config.Dir(), selected.Name, selected.Schema, changes)
		},
	})
}

// loadConfig lê a config do jogo; os problemas dela viram avisos.
func (a *app) loadConfig(selected game.Game) config.Values {
	cfg, warnings := config.Load(config.Dir(), selected.Name, selected.Schema)
	a.warnings = append(a.warnings, warnings...)
	return cfg
}

// choose mostra o menu e devolve o item escolhido; false se a pessoa desistiu
// (q, Ctrl+C, Esc), o terminal sumiu ou ctx foi cancelado.
func choose(ctx context.Context, screen tcell.Screen, title string, items []ui.Item, selected int) (int, bool) {
	target := canvas.New(screen)
	for {
		target.Clear()
		ui.Menu(target, title, items, selected)
		screen.Show()
		select {
		case <-ctx.Done():
			return 0, false
		case event := <-screen.EventQ():
			if _, ok := event.(*tcell.EventResize); ok {
				screen.Sync()
				continue
			}
			translated, ok := input.Translate(event)
			if !ok {
				continue
			}
			var choice ui.Choice
			selected, choice = ui.MenuKey(translated, selected, len(items))
			switch choice {
			case ui.Chosen:
				return selected, true
			case ui.Cancelled:
				return 0, false
			}
		}
	}
}
