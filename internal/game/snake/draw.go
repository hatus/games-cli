package snake

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui"
	"github.com/hatus/go-libs/tui/canvas"

	"github.com/hatus/games-cli/internal/loop"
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
func drawGame(canvas canvas.Canvas, game *Game, top []Top) tui.Area {
	cols, rows := canvas.Size()
	needCols, needRows := Need(game.width, game.height)
	side := panelFits(cols, needCols)
	originX := (cols - needCols - sideWidth(side)) / 2
	originY := (rows-needRows)/2 + 1
	section := 3
	switch {
	case game.height >= 16:
		section = 9
	case game.height >= 12:
		section = 7
	}
	if side {
		drawPanel(canvas, game, originX+needCols-1, originY, section, top)
	} else {
		drawHeader(canvas, game, originX, originY, needCols)
	}
	tui.Frame(canvas, originX, originY, needCols, game.height+2)
	if side {
		edge := originX + needCols - 1
		canvas.Put(edge, originY, "┬", tui.Border())
		canvas.Put(edge, originY+section, "├", tui.Border())
		canvas.Put(edge, originY+game.height+1, "┴", tui.Border())
	}
	drawCells(canvas, game, originX, originY)
	drawFooter(canvas, originX, originY+game.height+2, cols-originX)
	return tui.Area{X: originX + 1, Width: needCols - 2}
}

// drawFooter escreve os atalhos abaixo do tabuleiro. Sem largura, o ? vai sem
// rótulo, para caber os três no menor tabuleiro; com sobra, entra a pausa.
func drawFooter(canvas canvas.Canvas, x, y, width int) {
	keys := []tui.Hint{{Key: "?", Label: "atalhos"}, {Key: "c", Label: "config"}, {Key: "q", Label: "sair"}}
	if tui.HintsWidth(keys, width) > width {
		keys[0].Label = ""
	}
	withPause := append([]tui.Hint{{Key: "p/<space>", Label: "pausa"}}, keys...)
	if tui.HintsWidth(withPause, width) <= width {
		keys = withPause
	}
	tui.Hints(canvas, x, y, width, keys)
}

// drawCells desenha o chão, a fruta e a cobrinha dentro da moldura, cuja quina
// superior esquerda é (originX, originY).
func drawCells(canvas canvas.Canvas, game *Game, originX, originY int) {
	for y := range game.height {
		for x := range game.width {
			canvas.Text(originX+1+cellCols*x, originY+1+y, " ·", floorStyle)
		}
	}
	cell := func(point Point, style tcell.Style) {
		canvas.Text(originX+1+cellCols*point.X, originY+1+point.Y, "██", style)
	}
	if fruit, ok := game.Fruit(); ok {
		canvas.Wide(originX+1+cellCols*fruit.X, originY+1+fruit.Y, "🍎", fruitStyle)
	}
	for _, point := range slices.Backward(game.body[1:]) {
		cell(point, bodyStyle)
	}
	cell(game.body[0], headStyle)
}

func sideWidth(side bool) int {
	if side {
		return panelCols
	}
	return 0
}

// drawHeader é o placar compacto da tela estreita: nível e pontos acima da moldura.
func drawHeader(canvas canvas.Canvas, game *Game, originX, originY, boardCols int) {
	points := strconv.Itoa(game.score)
	level := "Nível " + strconv.Itoa(game.Level())
	canvas.Text(originX+1, originY-1, level, tui.Dim())
	// pontos no centro, ou mais à direita para não colar no nível
	pointsX := originX + (boardCols-utf8.RuneCountInString(points))/2
	minX := originX + 1 + utf8.RuneCountInString(level) + 2
	canvas.Text(max(pointsX, minX), originY-1, points, headerStyle)
}

// drawPanel é o painel à direita do tabuleiro: pontos, nível, frutas e Top 10.
// divider é a coluna da borda direita do tabuleiro, e section, a linha da
// divisória entre o placar e o ranking.
func drawPanel(canvas canvas.Canvas, game *Game, divider, originY, section int, top []Top) {
	inner := strings.Repeat("─", panelInner)
	canvas.Text(divider, originY, "┬"+inner+"╮", tui.Border())
	canvas.Text(divider, originY+game.height+1, "┴"+inner+"╯", tui.Border())
	for y := 1; y <= game.height; y++ {
		canvas.Put(divider+panelCols, originY+y, "│", tui.Border())
	}
	drawPoints(canvas, game, divider, originY, section)
	fruits := strconv.Itoa(game.fruits)
	fruitX := divider + panelInner - (4 + utf8.RuneCountInString(fruits))
	fruitY := originY + section - 1
	canvas.Text(fruitX, fruitY, "x", tui.Dim())
	canvas.Wide(fruitX+1, fruitY, "🍎", fruitStyle)
	canvas.Text(fruitX+3, fruitY, " "+fruits, tui.Dim())
	canvas.Text(divider+2, fruitY, "Nível "+strconv.Itoa(game.Level()), tui.Dim())
	canvas.Text(divider, originY+section, "├"+inner+"┤", tui.Border())
	canvas.Text(divider+2, originY+section+1, "Top 10", headerStyle)
	drawTop(canvas, divider, originY+section+2, game.height-section-1, top)
}

// drawPoints desenha os pontos em algarismos grandes, quando há altura e eles
// cabem; senão, em texto.
func drawPoints(canvas canvas.Canvas, game *Game, divider, originY, section int) {
	points := strconv.Itoa(game.score)
	if section < 6 || len(points) > 7 {
		x := divider + 1 + (panelInner-len(points))/2
		canvas.Text(x, originY+(section-1)/2, points, headStyle)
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
		canvas.Text(x, originY+topPadding+row, text, headStyle)
	}
}

// drawTop lista o ranking a partir da linha y, com no máximo room linhas.
func drawTop(canvas canvas.Canvas, divider, y, room int, top []Top) {
	x := divider + 2
	switch {
	case top == nil:
		canvas.Text(x, y, "Recordes indisponíveis", tui.Dim())
		return
	case len(top) == 0:
		canvas.Text(x, y, "Sem recordes", tui.Dim())
		return
	}
	for i, row := range top[:min(len(top), max(room, 0))] {
		points := strconv.Itoa(row.Score)
		if utf8.RuneCountInString(points) > 6 {
			points = points[:5] + "…"
		}
		entry := fmt.Sprintf("%2d. %s", i+1, points)
		canvas.Text(x, y+i, entry, tui.Dim())
		if i == 0 {
			crownX := x + utf8.RuneCountInString(entry)
			if utf8.RuneCountInString(points) < 6 {
				crownX++
			}
			canvas.Wide(crownX, y+i, "👑", tui.Dim())
		}
		canvas.Text(x+13, y+i, dateOrDash(row.Date), tui.Dim())
	}
}

func dateOrDash(date string) string {
	if date == "" {
		return "—"
	}
	return date
}

// drawSettings desenha o diálogo de configurações, ou o aviso se ele não couber.
func (s *Session) drawSettings() {
	if tui.SettingsFits(s.canvas) {
		tui.SettingsBox(s.canvas, &s.dialog.Settings)
		return
	}
	cols, rows := tui.SettingsNeed()
	tui.TooSmall(s.canvas, cols, rows)
}

// drawOverlay desenha a caixa que cobre a partida: modal, pausa ou contagem.
func (s *Session) drawOverlay(area tui.Area) {
	switch {
	case s.modal == helpModal:
		ui.HelpBox(s.canvas, area)
	case s.modal == quitModal:
		ui.QuitBox(s.canvas, area, s.game.Score(), s.store != nil)
	case s.loop.State() == loop.Paused:
		ui.PauseBox(s.canvas, area, s.loop.Reason() == loop.Focus)
	case s.loop.State() == loop.Resuming:
		ui.CountdownBox(s.canvas, area, s.loop.Countdown(), s.isStarting)
	}
}
