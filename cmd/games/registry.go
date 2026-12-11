package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/game/snake"
	"github.com/hatus/games-cli/internal/game/typer"
)

// namePattern é o formato do nome de um jogo.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// reserved são os subcomandos do `games`: nenhum jogo pode ter esses nomes.
var reserved = []string{"list", "size", "scores", "backup", "restore", "help"}

// controlChars sai da descrição: o `games list` é uma linha por jogo, com TAB
// entre o nome e a descrição.
var controlChars = regexp.MustCompile(`[\x00-\x1f\x7f]+`)

// registry são os jogos do binário, em ordem de nome, com a descrição já limpa.
type registry []game.Game

// builtinGames são os jogos que acompanham o `games`. Para somar um jogo,
// acrescente-o aqui.
func builtinGames() []game.Game {
	return []game.Game{snake.Definition(), typer.Definition()}
}

func newRegistry(games ...game.Game) registry {
	for i := range games {
		games[i].Description = controlChars.ReplaceAllString(games[i].Description, " ")
	}
	return slices.SortedFunc(slices.Values(games), func(a, b game.Game) int {
		return strings.Compare(a.Name, b.Name)
	})
}

func (r registry) find(name string) (game.Game, bool) {
	for _, g := range r {
		if g.Name == name {
			return g, true
		}
	}
	return game.Game{}, false
}

// list é o texto do `games list`: nome, TAB, descrição, um jogo por linha. É o
// contrato com quem lista os jogos de fora.
func (r registry) list() string {
	var b strings.Builder
	for _, g := range r {
		b.WriteString(g.Name + "\t" + g.Description + "\n")
	}
	return b.String()
}
