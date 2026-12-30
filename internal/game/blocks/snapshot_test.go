package blocks

import (
	"fmt"
	"testing"

	"github.com/hatus/go-libs/tui/screentest"

	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/score"
)

// midGame é uma partida no meio, com uma peça que não cabe em lugar nenhum.
func midGame(f *fixture) {
	session := f.session
	session.game.board = boardFrom(f.t,
		"........", "........", "........", "#.....#.", "##....#.", "###..###", "#.#.##.#", "..#..#..")
	copy(session.game.board[5][:], []Color{SingleColor, SquareColor, RectangleColor})
	session.game.tray = [TraySize]Piece{
		parsePiece(CornerColor, "#.", "##"), parsePiece(LineColor, "###"), parsePiece(BigSquareColor, "###", "###", "###"),
	}
	session.game.score, session.game.lines, session.game.streak = 1240, 17, 2
	session.best = score.Best{Points: 3980, Exists: true}
	if _, err := f.store.Record(gameName, session.best.Points, 1, nil); err != nil { // o fim de jogo relê o banco
		f.t.Fatal(err)
	}
	session.cursor = Point{3, 4}
}

// TestSnapshots guarda a aparência de cada tela para pegar mudança visual sem intenção.
func TestSnapshots(t *testing.T) {
	screentest.Env(t)
	scenes := []struct {
		name string
		play func(*fixture)
	}{
		{"jogo", func(*fixture) {}},
		{"nao-cabe", func(f *fixture) { f.send(input.Right) }},
		{"usada", func(f *fixture) { f.send(input.Enter) }},
		{"ajuda", func(f *fixture) { f.send(input.Help) }},
		{"sair", func(f *fixture) { f.send(input.Quit) }},
		{"fim", func(f *fixture) { f.session.finish() }},
	}
	for _, size := range [][2]int{{80, 24}, {48, 11}, {28, 17}, {34, 25}, {80, 27}} {
		for _, scene := range scenes {
			name := fmt.Sprintf("%s-%dx%d", scene.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				fixture := newFixture(t, options{cols: size[0], rows: size[1]})
				midGame(fixture)
				scene.play(fixture)
				shoot(fixture, size, name)
			})
		}
	}
}

func TestSnapshotSmallTerminal(t *testing.T) {
	screentest.Env(t)
	shoot(newFixture(t, options{cols: 27, rows: 10}), [2]int{27, 10}, "pequeno-27x10")
}

func shoot(f *fixture, size [2]int, name string) {
	f.t.Helper()
	f.session.Draw()
	f.screen.Show()
	screentest.Assert(f.t, f.term, size[0], size[1], name)
}
