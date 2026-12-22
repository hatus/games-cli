package blocks

// Point é uma célula: X cresce para a direita e Y para baixo.
type Point struct{ X, Y int }

// Color é a cor de uma célula; NoColor é uma célula vazia.
type Color int

// Cores das peças, uma por família.
const (
	NoColor Color = iota
	SingleColor
	LineColor
	SquareColor
	RectangleColor
	BigSquareColor
	CornerColor
	BigCornerColor
)

// Piece é uma peça do jogo, encostada na origem. O valor zero é uma peça já usada.
type Piece struct {
	Cells         []Point
	Width, Height int
	Color         Color
}

// IsUsed diz se a peça já foi para o tabuleiro.
func (p Piece) IsUsed() bool { return len(p.Cells) == 0 }

// shapes são todas as peças. Elas não giram: cada orientação é uma peça.
var shapes = []Piece{
	parsePiece(SingleColor, "#"),
	parsePiece(LineColor, "##"),
	parsePiece(LineColor, "#", "#"),
	parsePiece(LineColor, "###"),
	parsePiece(LineColor, "#", "#", "#"),
	parsePiece(LineColor, "####"),
	parsePiece(LineColor, "#", "#", "#", "#"),
	parsePiece(SquareColor, "##", "##"),
	parsePiece(RectangleColor, "###", "###"),
	parsePiece(RectangleColor, "##", "##", "##"),
	parsePiece(BigSquareColor, "###", "###", "###"),
	parsePiece(CornerColor, "#.", "##"),
	parsePiece(CornerColor, ".#", "##"),
	parsePiece(CornerColor, "##", "#."),
	parsePiece(CornerColor, "##", ".#"),
	parsePiece(BigCornerColor, "#..", "#..", "###"),
	parsePiece(BigCornerColor, "..#", "..#", "###"),
	parsePiece(BigCornerColor, "###", "#..", "#.."),
	parsePiece(BigCornerColor, "###", "..#", "..#"),
}

// parsePiece lê o desenho de uma peça: # é célula, e as linhas têm a mesma largura.
func parsePiece(color Color, lines ...string) Piece {
	piece := Piece{Width: len(lines[0]), Height: len(lines), Color: color}
	for y, line := range lines {
		for x := range line {
			if line[x] == '#' {
				piece.Cells = append(piece.Cells, Point{X: x, Y: y})
			}
		}
	}
	return piece
}
