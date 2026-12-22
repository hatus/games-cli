// Package blocks é o quebra-cabeça de encaixar peças: três por rodada, num
// tabuleiro em que linhas e colunas completas somem.
//
// Este arquivo tem só as regras: sem terminal, relógio nem disco.
package blocks

import "math/rand/v2"

// Medidas do jogo.
const (
	Side     = 8 // células de cada lado do tabuleiro
	TraySize = 3 // peças por rodada

	clearPoints = 10 // pontos da primeira linha ou coluna limpa na jogada
)

// Options configura uma partida. Rand nulo usa o sorteio padrão.
type Options struct {
	// Rand devolve um número em [0, bound).
	Rand func(bound int) int
}

// Game é uma partida.
type Game struct {
	board  [Side][Side]Color // [y][x]
	tray   [TraySize]Piece
	score  int
	lines  int
	pieces int
	streak int
	rand   func(bound int) int
}

// New começa uma partida, já com as peças da primeira rodada.
func New(opts Options) *Game {
	game := &Game{rand: opts.Rand}
	if game.rand == nil {
		game.rand = rand.IntN
	}
	game.deal()
	return game
}

// Score são os pontos.
func (g *Game) Score() int { return g.score }

// Lines são as linhas e colunas limpas na partida.
func (g *Game) Lines() int { return g.lines }

// Pieces são as peças posicionadas.
func (g *Game) Pieces() int { return g.pieces }

// Streak são as jogadas seguidas que limparam algo, até a última.
func (g *Game) Streak() int { return g.streak }

// Fits diz se a peça cabe com o canto em origin: dentro do tabuleiro e só sobre
// células vazias. Uma peça já usada não cabe.
func (g *Game) Fits(piece Piece, origin Point) bool {
	isInside := origin.X >= 0 && origin.Y >= 0 && origin.X+piece.Width <= Side && origin.Y+piece.Height <= Side
	if piece.IsUsed() || !isInside {
		return false
	}
	for _, cell := range piece.Cells {
		if g.board[origin.Y+cell.Y][origin.X+cell.X] != NoColor {
			return false
		}
	}
	return true
}

// CanPlaceAnywhere diz se a peça cabe em algum lugar do tabuleiro.
func (g *Game) CanPlaceAnywhere(piece Piece) bool {
	for y := range Side {
		for x := range Side {
			if g.Fits(piece, Point{X: x, Y: y}) {
				return true
			}
		}
	}
	return false
}

// IsOver diz se nenhuma das peças que restam cabe.
func (g *Game) IsOver() bool {
	for _, piece := range g.tray {
		if g.CanPlaceAnywhere(piece) {
			return false
		}
	}
	return true
}

// Place solta a peça da posição slot com o canto em origin, limpa o que completou e
// soma os pontos. Quando as peças acabam, sorteia outras. Devolve quantas linhas
// e colunas sumiram; ok é falso, e nada muda, se a peça não cabe ali.
func (g *Game) Place(slot int, origin Point) (cleared int, ok bool) {
	piece := g.tray[slot]
	if !g.Fits(piece, origin) {
		return 0, false
	}
	for _, cell := range piece.Cells {
		g.board[origin.Y+cell.Y][origin.X+cell.X] = piece.Color
	}
	g.tray[slot] = Piece{}
	g.pieces++
	g.score += len(piece.Cells)

	cleared = g.clearFull()
	if cleared == 0 {
		g.streak = 0
	} else {
		g.streak++
		g.lines += cleared
		g.score += clearPoints * cleared * (cleared + 1) / 2 * g.streak
	}
	if g.isTrayEmpty() {
		g.deal()
	}
	return cleared, true
}

// clearFull apaga as linhas e colunas completas e diz quantas eram. Acha todas
// antes de apagar: num cruzamento, a linha e a coluna contam.
func (g *Game) clearFull() int {
	var fullRows, fullCols []int
	for i := range Side {
		isRowFull, isColFull := true, true
		for j := range Side {
			isRowFull = isRowFull && g.board[i][j] != NoColor
			isColFull = isColFull && g.board[j][i] != NoColor
		}
		if isRowFull {
			fullRows = append(fullRows, i)
		}
		if isColFull {
			fullCols = append(fullCols, i)
		}
	}
	for _, y := range fullRows {
		g.board[y] = [Side]Color{}
	}
	for _, x := range fullCols {
		for y := range Side {
			g.board[y][x] = NoColor
		}
	}
	return len(fullRows) + len(fullCols)
}

func (g *Game) isTrayEmpty() bool {
	for _, piece := range g.tray {
		if !piece.IsUsed() {
			return false
		}
	}
	return true
}

// deal sorteia as peças da rodada. Se nenhuma cabe, troca uma por outra que cabe:
// sempre há uma, porque o tabuleiro nunca fica cheio e existe a peça de uma célula.
func (g *Game) deal() {
	for slot := range g.tray {
		g.tray[slot] = shapes[g.rand(len(shapes))]
	}
	if !g.IsOver() {
		return
	}
	var fitting []Piece
	for _, shape := range shapes {
		if g.CanPlaceAnywhere(shape) {
			fitting = append(fitting, shape)
		}
	}
	g.tray[g.rand(TraySize)] = fitting[g.rand(len(fitting))]
}
