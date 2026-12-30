package blocks

import (
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui"

	"github.com/hatus/games-cli/internal/ui"
)

// Medidas da tela.
const (
	cellCols  = 2  // colunas de uma célula na escala 1; ela tem 1 linha
	maxScale  = 4  // acima disso o tabuleiro fica grande demais perto do painel
	panelCols = 30 // o painel à direita do tabuleiro, com a borda
	trayCols  = 28 // as três peças lado a lado
	trayRows  = 5  // os números e a peça mais alta, de 4 células
	slotCols  = 10 // a peça mais larga, de 4 células, e o respiro
	valueCols = 14 // da primeira à segunda coluna do placar
)

// layout é uma arrumação da tela e o tamanho que ela ocupa, com o rodapé. Só o
// tabuleiro cresce com a escala; o placar e as peças da rodada não.
type layout struct {
	cols, rows int
	scale      int
	isWide     bool // placar e peças ao lado do tabuleiro, não acima e abaixo
}

// boardCols são as colunas do tabuleiro, com a moldura.
func (l layout) boardCols() int { return Side*cellCols*l.scale + 2 }

// boardRows são as linhas do tabuleiro, com a moldura.
func (l layout) boardRows() int { return Side*l.scale + 2 }

func wideLayout(scale int) layout {
	plan := layout{scale: scale, isWide: true}
	plan.cols, plan.rows = plan.boardCols()+panelCols, plan.boardRows()+1
	return plan
}

func narrowLayout(scale int) layout {
	plan := layout{scale: scale}
	plan.cols, plan.rows = max(plan.boardCols(), trayCols), 1+plan.boardRows()+trayRows+1
	return plan
}

// layoutFor escolhe o layout de um terminal: a maior escala que cabe e, nela, o
// largo antes do estreito. Falso se nenhum cabe.
func layoutFor(cols, rows int) (layout, bool) {
	for scale := maxScale; scale >= 1; scale-- {
		for _, option := range []layout{wideLayout(scale), narrowLayout(scale)} {
			if cols >= option.cols && rows >= option.rows {
				return option, true
			}
		}
	}
	return layout{}, false
}

// Estilos do tabuleiro.
var (
	floorStyle   = tcell.StyleDefault.Foreground(tcell.PaletteColor(236))
	blockedStyle = tcell.StyleDefault.Foreground(tcell.PaletteColor(196))
	stuckStyle   = tcell.StyleDefault.Foreground(tcell.PaletteColor(240))
	valueStyle   = tcell.StyleDefault.Bold(true)
)

// palette é a cor de cada família de peças.
var palette = map[Color]tcell.Style{
	SingleColor:    tcell.StyleDefault.Foreground(tcell.PaletteColor(255)),
	LineColor:      tcell.StyleDefault.Foreground(tcell.PaletteColor(33)),
	SquareColor:    tcell.StyleDefault.Foreground(tcell.PaletteColor(220)),
	RectangleColor: tcell.StyleDefault.Foreground(tcell.PaletteColor(135)),
	BigSquareColor: tcell.StyleDefault.Foreground(tcell.PaletteColor(208)),
	CornerColor:    tcell.StyleDefault.Foreground(tcell.PaletteColor(76)),
	BigCornerColor: tcell.StyleDefault.Foreground(tcell.PaletteColor(44)),
}

// Draw desenha o quadro inteiro.
func (s *Session) Draw() {
	s.canvas.Clear()
	cols, rows := s.canvas.Size()
	plan, ok := layoutFor(cols, rows)
	if !ok {
		s.drawWithoutBoard(rows)
		return
	}
	originX, originY := (cols-plan.cols)/2, (rows-plan.rows)/2
	area := tui.Area{X: originX, Width: plan.cols}
	if plan.isWide {
		s.drawWide(plan, originX, originY)
		area = tui.Area{X: originX + 1, Width: plan.cols - 2}
	} else {
		s.drawNarrow(plan, originX, originY)
	}
	s.drawFooter(originX, originY+plan.rows-1, cols-originX)
	s.drawOverlay(area)
}

// drawWithoutBoard é a tela de um terminal pequeno: o resultado, se a partida
// acabou, ou o tamanho que falta.
func (s *Session) drawWithoutBoard(rows int) {
	if s.over != nil {
		ui.GameOver(s.canvas, tui.Area{}, *s.over)
		return
	}
	need := wideLayout(1)
	if narrow := narrowLayout(1); rows >= narrow.rows {
		need = narrow
	}
	tui.TooSmall(s.canvas, need.cols, need.rows)
}

// drawWide põe o placar e as peças à direita do tabuleiro, na mesma moldura.
func (s *Session) drawWide(plan layout, originX, originY int) {
	divider := originX + plan.boardCols() - 1
	bottom := originY + plan.boardRows() - 1
	tui.Frame(s.canvas, originX, originY, plan.cols, plan.boardRows())
	s.canvas.Put(divider, originY, "┬", tui.Border())
	for y := originY + 1; y < bottom; y++ {
		s.canvas.Put(divider, y, "│", tui.Border())
	}
	s.canvas.Put(divider, bottom, "┴", tui.Border())
	s.drawBoard(originX+1, originY+1, plan.scale)

	left := divider + 2
	right := left + valueCols
	s.drawValue(left, originY+1, "Pontos ", strconv.Itoa(s.game.Score()))
	s.drawValue(right, originY+1, "Recorde ", s.bestText())
	s.drawValue(left, originY+2, "Linhas ", strconv.Itoa(s.game.Lines()))
	s.drawValue(right, originY+2, "Sequência ", "x"+strconv.Itoa(s.game.Streak()))
	s.drawTray(left, originY+4)
}

// drawNarrow põe o placar acima do tabuleiro e as peças abaixo.
func (s *Session) drawNarrow(plan layout, originX, originY int) {
	left := originX + (plan.cols-trayCols)/2
	s.drawValue(left, originY, "Pontos ", strconv.Itoa(s.game.Score()))
	s.drawValue(left+valueCols, originY, "Recorde ", s.bestText())
	frameX := originX + (plan.cols-plan.boardCols())/2
	tui.Frame(s.canvas, frameX, originY+1, plan.boardCols(), plan.boardRows())
	s.drawBoard(frameX+1, originY+2, plan.scale)
	s.drawTray(left, originY+1+plan.boardRows())
}

func (s *Session) drawValue(x, y int, label, value string) {
	s.canvas.Text(x, y, label, tui.Dim())
	s.canvas.Text(x+len([]rune(label)), y, value, valueStyle)
}

// bestText é o recorde, que acompanha a partida quando ela o passa.
func (s *Session) bestText() string {
	if s.store == nil || s.best.Err != nil {
		return "—"
	}
	return strconv.Itoa(max(s.best.Points, s.game.Score()))
}

// drawBoard desenha as células e, com a partida em curso, onde a peça vai cair.
func (s *Session) drawBoard(originX, originY, scale int) {
	for y, row := range s.game.board {
		for x, color := range row {
			cellX, cellY := originX+cellCols*scale*x, originY+scale*y
			if color != NoColor {
				s.fillCell(cellX, cellY, scale, "█", palette[color])
				continue
			}
			s.fillCell(cellX, cellY, scale, " ", floorStyle)
			s.canvas.Put(cellX+scale, cellY+scale/2, "·", floorStyle)
		}
	}
	if s.over == nil {
		s.drawPreview(originX, originY, scale)
	}
}

// drawPreview mostra onde a peça escolhida vai cair, em vermelho se não cabe ali.
func (s *Session) drawPreview(originX, originY, scale int) {
	piece := s.game.tray[s.slot]
	style := palette[piece.Color]
	if !s.game.Fits(piece, s.cursor) {
		style = blockedStyle
	}
	for _, cell := range piece.Cells {
		x, y := s.cursor.X+cell.X, s.cursor.Y+cell.Y
		s.fillCell(originX+cellCols*scale*x, originY+scale*y, scale, "▒", style)
	}
}

// fillCell preenche com glyph a célula de canto superior esquerdo (x, y) na tela.
func (s *Session) fillCell(x, y, scale int, glyph string, style tcell.Style) {
	line := strings.Repeat(glyph, cellCols*scale)
	for row := range scale {
		s.canvas.Text(x, y+row, line, style)
	}
}

// drawTray desenha as peças da rodada, a escolhida entre > e <. A que não cabe em
// lugar nenhum fica apagada, e a já usada deixa o espaço vazio.
func (s *Session) drawTray(originX, originY int) {
	for slot, piece := range s.game.tray {
		if piece.IsUsed() {
			continue
		}
		x := originX + slot*slotCols
		number := strconv.Itoa(slot + 1)
		if slot == s.slot && s.over == nil {
			s.canvas.Text(x, originY, ">"+number+"<", tui.Title())
		} else {
			s.canvas.Text(x+1, originY, number, tui.Dim())
		}
		style := palette[piece.Color]
		if !s.game.CanPlaceAnywhere(piece) {
			style = stuckStyle
		}
		for _, cell := range piece.Cells {
			s.canvas.Text(x+cellCols*cell.X, originY+1+cell.Y, "██", style)
		}
	}
}

// drawFooter escreve os atalhos; sem largura, saem os menos necessários. No fim de
// jogo só valem os da caixa.
func (s *Session) drawFooter(x, y, width int) {
	if s.over != nil {
		return
	}
	drop, help, quit := tui.Hint{Key: "Enter", Label: "solta"}, tui.Hint{Key: "?", Label: "atalhos"}, tui.Hint{Key: "q", Label: "sair"}
	choose := tui.Hint{Key: "1-3", Label: "peça"}
	options := [][]tui.Hint{
		{{Key: "setas", Label: "move"}, choose, drop, help, quit},
		{choose, drop, help, quit},
		{drop, {Key: "?"}, quit},
	}
	for i, hints := range options {
		if i == len(options)-1 || tui.HintsWidth(hints, width) <= width {
			tui.Hints(s.canvas, x, y, width, hints)
			return
		}
	}
}

// drawOverlay desenha a caixa que cobre a partida: fim de jogo ou modal.
func (s *Session) drawOverlay(area tui.Area) {
	switch {
	case s.over != nil:
		ui.GameOver(s.canvas, area, *s.over)
	case s.modal == helpModal:
		helpBox().Draw(s.canvas, area)
	case s.modal == quitModal:
		ui.QuitBox(s.canvas, area, s.game.Score(), s.store != nil)
	}
}

func helpBox() tui.Dialog {
	return tui.Dialog{Title: "Atalhos", TitleStyle: tui.Title(), Sections: [][]tui.Row{{
		tui.Action("↑↓←→", "mover"), tui.Action("wasd/hjkl", "mover"),
		tui.Action("1-3", "peça"), tui.Action("Enter", "soltar"), tui.Action("<space>", "soltar"),
		tui.Action("q", "sair"), tui.Action("Ctrl+C", "sai já"), tui.Action("?/Esc", "fecha"),
	}}}
}
