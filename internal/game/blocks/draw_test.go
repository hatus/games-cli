package blocks

import (
	"strings"
	"testing"

	"github.com/hatus/games-cli/internal/input"
)

func TestLayoutFor(t *testing.T) {
	for _, tc := range []struct {
		cols, rows, scale int
		isWide            bool
	}{
		{48, 11, 1, true},
		{28, 17, 1, false},
		{63, 19, 1, true},
		{64, 18, 1, true},
		{64, 19, 2, true},
		{34, 25, 2, false},
		{64, 25, 2, true}, // no empate, o largo
		{50, 33, 3, false},
		{64, 33, 3, false}, // a escala maior vence o painel ao lado
		{80, 27, 3, true},
		{66, 41, 4, false},
		{96, 35, 4, true},
		{300, 100, 4, true},
		{47, 16, 0, false},
		{27, 40, 0, false},
	} {
		plan, ok := layoutFor(tc.cols, tc.rows)
		if ok != (tc.scale > 0) || plan.scale != tc.scale || plan.isWide != tc.isWide {
			t.Errorf("%dx%d: escala %d, largo %v (%v); quero %d, %v", tc.cols, tc.rows, plan.scale, plan.isWide, ok, tc.scale, tc.isWide)
		}
		if plan.cols > tc.cols || plan.rows > tc.rows {
			t.Errorf("%dx%d: o layout ocupa %dx%d", tc.cols, tc.rows, plan.cols, plan.rows)
		}
	}
}

// A janela muda no meio da partida: o tabuleiro muda de escala, e a partida não.
func TestResizeRescalesTheBoard(t *testing.T) {
	f := newFixture(t, options{cols: 48, rows: 11})
	f.send(input.Enter, input.Right)
	before := *f.session.game
	for _, tc := range []struct{ cols, rows, scale int }{{64, 19, 2}, {96, 35, 4}, {28, 17, 1}, {80, 27, 3}} {
		f.resize(tc.cols, tc.rows)
		text := f.screenText()
		// a prévia é a peça de uma célula: 2 x 1 na escala 1
		if got, want := strings.Count(text, "▒"), 2*tc.scale*tc.scale; got != want {
			t.Errorf("%dx%d: prévia com %d caracteres, quero %d", tc.cols, tc.rows, got, want)
		}
	}
	if f.session.game.board != before.board || f.session.game.Score() != before.Score() {
		t.Error("redimensionar mudou a partida")
	}
}
