package blocks

import (
	"fmt"
	"slices"
	"testing"
)

// first sorteia sempre o primeiro: todas as peças são a de uma célula.
func first(int) int { return 0 }

// boardFrom monta o tabuleiro de um desenho: # é célula ocupada.
func boardFrom(t *testing.T, lines ...string) (board [Side][Side]Color) {
	t.Helper()
	if len(lines) != Side {
		t.Fatalf("o desenho tem %d linhas, quero %d", len(lines), Side)
	}
	for y, line := range lines {
		if len(line) != Side {
			t.Fatalf("linha %d com %d células, quero %d", y, len(line), Side)
		}
		for x, char := range line {
			if char == '#' {
				board[y][x] = LineColor
			}
		}
	}
	return board
}

func occupied(game *Game) (total int) {
	for _, row := range game.board {
		for _, color := range row {
			if color != NoColor {
				total++
			}
		}
	}
	return total
}

func TestShapes(t *testing.T) {
	if len(shapes) != 19 {
		t.Errorf("%d peças, quero 19", len(shapes))
	}
	seen := map[string]bool{}
	for i, piece := range shapes {
		key := fmt.Sprint(piece.Cells)
		if seen[key] {
			t.Errorf("peça %d repetida: %s", i, key)
		}
		seen[key] = true
		var width, height int
		left, top := Side, Side
		for _, cell := range piece.Cells {
			width, height = max(width, cell.X+1), max(height, cell.Y+1)
			left, top = min(left, cell.X), min(top, cell.Y)
		}
		if left != 0 || top != 0 {
			t.Errorf("peça %d longe da origem: %s", i, key)
		}
		if width != piece.Width || height != piece.Height || width > 4 || height > 4 {
			t.Errorf("peça %d mede %dx%d e diz %dx%d", i, width, height, piece.Width, piece.Height)
		}
		if piece.Color == NoColor {
			t.Errorf("peça %d sem cor", i)
		}
	}
}

func TestFits(t *testing.T) {
	game := New(Options{Rand: first})
	game.board[4][4] = LineColor
	square := parsePiece(SquareColor, "##", "##")
	corner := parsePiece(CornerColor, "#.", "##")
	for _, tc := range []struct {
		name  string
		piece Piece
		at    Point
		want  bool
	}{
		{"canto de cima", square, Point{0, 0}, true},
		{"canto de baixo", square, Point{6, 6}, true},
		{"passa da direita", square, Point{7, 0}, false},
		{"passa de baixo", square, Point{0, 7}, false},
		{"fora à esquerda", square, Point{-1, 0}, false},
		{"acima", square, Point{0, -1}, false},
		{"sobre outra", square, Point{3, 3}, false},
		{"o vazio da peça sobre a ocupada", corner, Point{3, 4}, true},
		{"peça usada", Piece{}, Point{0, 0}, false},
	} {
		if got := game.Fits(tc.piece, tc.at); got != tc.want {
			t.Errorf("%s: %v, quero %v", tc.name, got, tc.want)
		}
	}
}

func TestPlaceClears(t *testing.T) {
	const empty = "........"
	for _, tc := range []struct {
		name                 string
		board                []string
		piece                Piece
		at                   Point
		cleared, score, left int
	}{
		{"nada", []string{empty, empty, empty, empty, empty, empty, empty, empty},
			parsePiece(LineColor, "###"), Point{0, 0}, 0, 3, 3},
		{"uma linha", []string{"#######.", "#.......", empty, empty, empty, empty, empty, empty},
			parsePiece(SingleColor, "#"), Point{7, 0}, 1, 1 + 10, 1},
		{"uma coluna", []string{".#......", "#.......", "#.......", "#.......", "#.......", "#.......", "#.......", "#......."},
			parsePiece(SingleColor, "#"), Point{0, 0}, 1, 1 + 10, 1},
		{"cruzamento", []string{".#######", "#.......", "#.......", "#.......", "#.......", "#.......", "#.......", "#......#"},
			parsePiece(SingleColor, "#"), Point{0, 0}, 2, 1 + 30, 1},
		{"três linhas", []string{"#######.", "#######.", "#######.", "#.......", empty, empty, empty, empty},
			parsePiece(LineColor, "#", "#", "#"), Point{7, 0}, 3, 3 + 60, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			game := New(Options{Rand: first})
			game.board = boardFrom(t, tc.board...)
			game.tray[1] = tc.piece
			cleared, ok := game.Place(1, tc.at)
			if !ok || cleared != tc.cleared || game.Score() != tc.score || game.Lines() != tc.cleared {
				t.Errorf("ok %v, limpou %d (%d no total), %d pontos; quero %d e %d", ok, cleared, game.Lines(), game.Score(), tc.cleared, tc.score)
			}
			if got := occupied(game); got != tc.left {
				t.Errorf("sobraram %d células, quero %d", got, tc.left)
			}
			if !game.tray[1].IsUsed() || game.Pieces() != 1 {
				t.Error("a peça deveria estar usada e contada")
			}
		})
	}
}

func TestPlaceWhereItDoesNotFitChangesNothing(t *testing.T) {
	game := New(Options{Rand: first})
	game.board[0][0] = LineColor
	before := *game
	if _, ok := game.Place(0, Point{0, 0}); ok {
		t.Error("soltou sobre outra peça")
	}
	if game.board != before.board || game.Score() != 0 || game.Pieces() != 0 || game.tray[0].IsUsed() {
		t.Error("uma jogada recusada mudou a partida")
	}
}

func TestStreakMultipliesAndResets(t *testing.T) {
	game := New(Options{Rand: first})
	almostFull := [Side]Color{0, 1, 1, 1, 1, 1, 1, 1}
	for i, want := range []int{11, 11 + 21} {
		game.board[0] = almostFull
		game.Place(i, Point{0, 0})
		if game.Score() != want || game.Streak() != i+1 {
			t.Errorf("jogada %d: %d pontos e sequência %d, quero %d e %d", i, game.Score(), game.Streak(), want, i+1)
		}
	}
	game.Place(2, Point{0, 0})
	if game.Streak() != 0 {
		t.Errorf("sequência %d depois de uma jogada que não limpou", game.Streak())
	}
}

func TestDealsAgainOnlyWhenTheTrayIsEmpty(t *testing.T) {
	game := New(Options{Rand: first})
	for slot := range TraySize {
		if game.tray[slot].IsUsed() {
			t.Fatalf("a peça %d já veio usada", slot)
		}
		game.Place(slot, Point{slot * 2, 0})
		if slot < TraySize-1 && !game.tray[slot].IsUsed() {
			t.Errorf("sorteou antes de acabar a rodada, na peça %d", slot)
		}
	}
	if slices.ContainsFunc(game.tray[:], Piece.IsUsed) {
		t.Error("a rodada nova deveria vir completa")
	}
}

func TestDealAlwaysGivesAPieceThatFits(t *testing.T) {
	// só uma célula livre, e o sorteio insiste na última peça, que não cabe
	last := func(bound int) int { return bound - 1 }
	game := New(Options{Rand: last})
	for y := range Side {
		for x := range Side {
			game.board[y][x] = LineColor
		}
	}
	game.board[3][5] = NoColor
	game.deal()
	if game.IsOver() {
		t.Error("nenhuma peça da rodada cabe")
	}
}

// stuckBoard deixa livres só células isoladas: cabe apenas a peça de uma célula.
func stuckBoard(t *testing.T) [Side][Side]Color {
	return boardFrom(t, ".#######", "#.######", "##.#####", "###.####", "####.###", "#####.##", "######.#", "#######.")
}

func TestIsOver(t *testing.T) {
	game := New(Options{Rand: first})
	game.board = stuckBoard(t)
	if game.IsOver() {
		t.Error("a peça de uma célula ainda cabe")
	}
	line := parsePiece(LineColor, "##")
	game.tray = [TraySize]Piece{{}, line, line}
	if !game.IsOver() {
		t.Error("nenhuma peça que resta cabe")
	}
}

// Partidas inteiras com o sorteio de verdade: toda rodada nova tem jogada, e
// nenhuma jogada deixa uma linha ou coluna completa.
func TestRandomGames(t *testing.T) {
	for range 200 {
		game := New(Options{})
		for !game.IsOver() {
			placeAnywhere(t, game)
			if game.clearFull() != 0 {
				t.Fatal("sobrou uma linha completa")
			}
			if !slices.ContainsFunc(game.tray[:], Piece.IsUsed) && game.IsOver() {
				t.Fatal("a rodada nova não tem jogada")
			}
		}
	}
}

func placeAnywhere(t *testing.T, game *Game) {
	t.Helper()
	for slot := range TraySize {
		for i := range Side * Side {
			if _, ok := game.Place(slot, Point{X: i % Side, Y: i / Side}); ok {
				return
			}
		}
	}
	t.Fatal("não achou jogada numa partida em curso")
}
