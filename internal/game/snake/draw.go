package snake

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/ui"
)

// Cores da cobrinha.
var (
	headStyle   = tcell.StyleDefault.Foreground(tcell.PaletteColor(156)).Bold(true)
	bodyStyle   = tcell.StyleDefault.Foreground(tcell.PaletteColor(71))
	fruitStyle  = tcell.StyleDefault.Foreground(tcell.PaletteColor(179))
	floorStyle  = tcell.StyleDefault.Foreground(tcell.PaletteColor(236))
	headerStyle = tcell.StyleDefault.Bold(true)
)

// Medidas do painel lateral, à direita do tabuleiro.
const (
	panelInner = 29 // colunas entre a divisória e a borda direita
	panelCols  = panelInner + 1
)

// panelFits diz se o painel cabe ao lado de um tabuleiro de needCols colunas.
func panelFits(cols, needCols int) bool { return cols >= needCols+panelCols }

// Top é uma linha do ranking mostrado no painel.
type Top struct {
	Score int
	Date  string // "15/01/26 16:20"; vazio vira "—"
}

// bigDigits são os algarismos do placar grande, 3 colunas por 5 linhas.
var bigDigits = [10][5]string{
	{"███", "█ █", "█ █", "█ █", "███"},
	{" █ ", "██ ", " █ ", " █ ", "███"},
	{"███", "  █", "███", "█  ", "███"},
	{"███", "  █", "███", "  █", "███"},
	{"█ █", "█ █", "███", "  █", "  █"},
	{"███", "█  ", "███", "  █", "███"},
	{"███", "█  ", "███", "█ █", "███"},
	{"███", "  █", "  █", "  █", "  █"},
	{"███", "█ █", "███", "█ █", "███"},
	{"███", "█ █", "███", "  █", "███"},
}

// drawGame desenha o tabuleiro, o placar e o ranking, e devolve a faixa de colunas
// do tabuleiro, onde as caixas se centralizam. top nil é "Recordes
// indisponíveis"; vazio, "Sem recordes".
func drawGame(c canvas.Canvas, g *Game, top []Top) ui.Area {
	cols, rows := c.Size()
	needCols, needRows := Need(g.width, g.height)
	side := panelFits(cols, needCols)
	ox := (cols - needCols - sideWidth(side)) / 2
	oy := (rows-needRows)/2 + 1
	section := 3
	switch {
	case g.height >= 16:
		section = 9
	case g.height >= 12:
		section = 7
	}
	if side {
		drawPanel(c, g, ox+needCols-1, oy, section, top)
	} else {
		drawHeader(c, g, ox, oy, needCols)
	}
	ui.Frame(c, ox, oy, needCols, g.height+2)
	if side {
		edge := ox + needCols - 1
		c.Put(edge, oy, "┬", ui.Border)
		c.Put(edge, oy+section, "├", ui.Border)
		c.Put(edge, oy+g.height+1, "┴", ui.Border)
	}
	drawCells(c, g, ox, oy)
	drawFooter(c, ox, oy+g.height+2, cols-ox)
	return ui.Area{X: ox + 1, Width: needCols - 2}
}

// drawFooter escreve os atalhos abaixo do tabuleiro. Sem largura, o ? vai sem
// rótulo, para caber os três no menor tabuleiro; com sobra, entra a pausa.
func drawFooter(c canvas.Canvas, x, y, width int) {
	keys := [][2]string{{"?", "atalhos"}, {"c", "config"}, {"q", "sair"}}
	if ui.HintsWidth(keys, width) > width {
		keys[0][1] = ""
	}
	withPause := append([][2]string{{"p/<space>", "pausa"}}, keys...)
	if ui.HintsWidth(withPause, width) <= width {
		keys = withPause
	}
	ui.Hints(c, x, y, width, keys)
}

// drawCells desenha o chão, a fruta e a cobrinha dentro da moldura, cuja quina
// superior esquerda é (ox, oy).
func drawCells(c canvas.Canvas, g *Game, ox, oy int) {
	for y := range g.height {
		for x := range g.width {
			c.Text(ox+1+cellCols*x, oy+1+y, " ·", floorStyle)
		}
	}
	cell := func(p Point, style tcell.Style) {
		c.Text(ox+1+cellCols*p.X, oy+1+p.Y, "██", style)
	}
	if fruit, ok := g.Fruit(); ok {
		c.Wide(ox+1+cellCols*fruit.X, oy+1+fruit.Y, "🍎", fruitStyle)
	}
	for _, p := range slices.Backward(g.body[1:]) {
		cell(p, bodyStyle)
	}
	cell(g.body[0], headStyle)
}

func sideWidth(side bool) int {
	if side {
		return panelCols
	}
	return 0
}

// drawHeader é o placar compacto da tela estreita: nível e pontos acima da moldura.
func drawHeader(c canvas.Canvas, g *Game, ox, oy, boardCols int) {
	points := strconv.Itoa(g.score)
	level := "Nível " + strconv.Itoa(g.Level())
	c.Text(ox+1, oy-1, level, ui.Dim)
	// pontos no centro, ou mais à direita para não colar no nível
	pointsX := ox + (boardCols-utf8.RuneCountInString(points))/2
	minX := ox + 1 + utf8.RuneCountInString(level) + 2
	c.Text(max(pointsX, minX), oy-1, points, headerStyle)
}

// drawPanel é o painel à direita do tabuleiro: pontos, nível, frutas e Top 10.
// divider é a coluna da borda direita do tabuleiro, e section, a linha da
// divisória entre o placar e o ranking.
func drawPanel(c canvas.Canvas, g *Game, divider, oy, section int, top []Top) {
	inner := strings.Repeat("─", panelInner)
	c.Text(divider, oy, "┬"+inner+"╮", ui.Border)
	c.Text(divider, oy+g.height+1, "┴"+inner+"╯", ui.Border)
	for y := 1; y <= g.height; y++ {
		c.Put(divider+panelCols, oy+y, "│", ui.Border)
	}
	drawPoints(c, g, divider, oy, section)
	fruits := strconv.Itoa(g.fruits)
	fruitX := divider + panelInner - (4 + utf8.RuneCountInString(fruits))
	fruitY := oy + section - 1
	c.Text(fruitX, fruitY, "x", ui.Dim)
	c.Wide(fruitX+1, fruitY, "🍎", fruitStyle)
	c.Text(fruitX+3, fruitY, " "+fruits, ui.Dim)
	c.Text(divider+2, fruitY, "Nível "+strconv.Itoa(g.Level()), ui.Dim)
	c.Text(divider, oy+section, "├"+inner+"┤", ui.Border)
	c.Text(divider+2, oy+section+1, "Top 10", headerStyle)
	drawTop(c, divider, oy+section+2, g.height-section-1, top)
}

// drawPoints desenha os pontos em algarismos grandes, quando há altura e eles
// cabem; senão, em texto.
func drawPoints(c canvas.Canvas, g *Game, divider, oy, section int) {
	points := strconv.Itoa(g.score)
	if section < 6 || len(points) > 7 {
		x := divider + 1 + (panelInner-len(points))/2
		c.Text(x, oy+(section-1)/2, points, headStyle)
		return
	}
	topPadding := 1
	if section == 9 {
		topPadding = 2
	}
	for row := range 5 {
		parts := make([]string, len(points))
		for i, digit := range points {
			parts[i] = bigDigits[digit-'0'][row]
		}
		text := strings.Join(parts, " ")
		x := divider + 1 + (panelInner-utf8.RuneCountInString(text))/2
		c.Text(x, oy+topPadding+row, text, headStyle)
	}
}

// drawTop lista o ranking a partir da linha y, com no máximo room linhas.
func drawTop(c canvas.Canvas, divider, y, room int, top []Top) {
	x := divider + 2
	switch {
	case top == nil:
		c.Text(x, y, "Recordes indisponíveis", ui.Dim)
		return
	case len(top) == 0:
		c.Text(x, y, "Sem recordes", ui.Dim)
		return
	}
	for i, row := range top[:min(len(top), max(room, 0))] {
		points := strconv.Itoa(row.Score)
		if utf8.RuneCountInString(points) > 6 {
			points = points[:5] + "…"
		}
		entry := fmt.Sprintf("%2d. %s", i+1, points)
		c.Text(x, y+i, entry, ui.Dim)
		if i == 0 {
			crownX := x + utf8.RuneCountInString(entry)
			if utf8.RuneCountInString(points) < 6 {
				crownX++
			}
			c.Wide(crownX, y+i, "👑", ui.Dim)
		}
		c.Text(x+13, y+i, dateOrDash(row.Date), ui.Dim)
	}
}

func dateOrDash(date string) string {
	if date == "" {
		return "—"
	}
	return date
}
