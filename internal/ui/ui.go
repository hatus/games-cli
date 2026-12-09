// Package ui são as peças de tela comuns aos jogos: caixas centralizadas, pausa,
// contagem, ajuda, confirmação de saída, game over, aviso de terminal pequeno e
// o menu.
//
// Todo texto é de uma coluna por caractere (sem emoji nem CJK).
package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/input"
)

// Estilos comuns aos jogos.
var (
	Border   = tcell.StyleDefault.Foreground(tcell.PaletteColor(245))
	Title    = tcell.StyleDefault.Foreground(tcell.PaletteColor(220)).Bold(true)
	Dim      = tcell.StyleDefault.Foreground(tcell.PaletteColor(244))
	Selected = tcell.StyleDefault.Foreground(tcell.PaletteColor(0)).Background(tcell.PaletteColor(114)).Bold(true)

	won  = tcell.StyleDefault.Foreground(tcell.PaletteColor(114)).Bold(true)
	lost = tcell.StyleDefault.Foreground(tcell.PaletteColor(167)).Bold(true)
)

// Area é a faixa de colunas onde uma caixa é centralizada. O valor zero é a tela
// toda.
type Area struct {
	X, Width int
}

func (a Area) width(c canvas.Canvas) int {
	if a.Width == 0 {
		cols, _ := c.Size()
		return cols
	}
	return a.Width
}

type line struct {
	text  string
	style tcell.Style
}

func plain(texts ...string) []line {
	lines := make([]line, len(texts))
	for i, text := range texts {
		lines[i] = line{text, tcell.StyleDefault}
	}
	return lines
}

func titled(title string, lines []line) []line {
	return append([]line{{title, Title}, {"", tcell.StyleDefault}}, lines...)
}

// Frame desenha uma moldura de cantos arredondados.
func Frame(c canvas.Canvas, x, y, width, height int) {
	edge := strings.Repeat("─", max(width-2, 0))
	c.Text(x, y, "╭"+edge+"╮", Border)
	c.Text(x, y+height-1, "╰"+edge+"╯", Border)
	for row := y + 1; row < y+height-1; row++ {
		c.Put(x, row, "│", Border)
		c.Put(x+width-1, row, "│", Border)
	}
}

// box desenha uma caixa centralizada na área, apagando o que está atrás. Linha
// mais larga que a área perde o fim (com …), nunca o começo.
func box(c canvas.Canvas, area Area, padding int, lines []line) {
	_, rows := c.Size()
	areaWidth := area.width(c)
	limit := max(areaWidth-2-2*padding, 1)
	inner := 0
	for i, l := range lines {
		if text := []rune(l.text); len(text) > limit {
			lines[i].text = string(text[:limit-1]) + "…"
		}
		inner = max(inner, utf8.RuneCountInString(lines[i].text))
	}
	width := min(inner+2+2*padding, areaWidth)
	height := min(len(lines)+2, rows)
	x := area.X + (areaWidth-width)/2
	y := (rows - height) / 2
	for row := y; row < y+height; row++ {
		c.Text(x, row, strings.Repeat(" ", width), tcell.StyleDefault)
	}
	Frame(c, x, y, width, height)
	for i, l := range lines[:max(min(len(lines), height-2), 0)] {
		c.Text(x+(width-utf8.RuneCountInString(l.text))/2, y+1+i, l.text, l.style)
	}
}

// aligned dá a mesma largura aos textos: a caixa centraliza o bloco e as colunas
// ficam alinhadas.
func aligned(texts ...string) []string {
	width := 0
	for _, text := range texts {
		width = max(width, utf8.RuneCountInString(text))
	}
	for i, text := range texts {
		texts[i] = text + strings.Repeat(" ", width-utf8.RuneCountInString(text))
	}
	return texts
}

// PauseBox é a caixa de pausa; na pausa por foco o p também retoma.
func PauseBox(c canvas.Canvas, area Area, byFocus bool) {
	keys := []string{"[p] Continuar", "[q] Sair"}
	if byFocus {
		box(c, area, 2, titled("Sem foco", plain(append([]string{"Aguarda foco", ""}, keys...)...)))
		return
	}
	box(c, area, 2, titled("Pausa", plain(keys...)))
}

// CountdownBox é a contagem antes do início ou da retomada.
func CountdownBox(c canvas.Canvas, area Area, seconds int, starting bool) {
	label := "Retoma em"
	if starting {
		label = "Começa em"
	}
	box(c, area, 2, plain(fmt.Sprintf("%s %d", label, seconds)))
}

// HelpBox mostra os atalhos em duas colunas. Cabe no menor tabuleiro (16 colunas
// úteis) e no menor terminal (12 linhas): o título vai sem a linha em branco,
// para sobrar o rodapé.
func HelpBox(c canvas.Canvas, area Area) {
	var keys []string
	for _, k := range [][2]string{
		{"↑↓←→", "mover"}, {"wasd", "mover"}, {"hjkl", "mover"}, {"p", "pausa"},
		{"espaço", "pausa"}, {"P", "só pausa"}, {"q", "sair"}, {"?/Esc", "fecha"},
	} {
		keys = append(keys, fmt.Sprintf("%-7s%s", k[0], k[1]))
	}
	box(c, area, 1, append([]line{{"Atalhos", Title}}, plain(aligned(keys...)...)...))
}

// QuitBox confirma a saída no meio da partida. Sem pontos, não os mostra.
func QuitBox(c canvas.Canvas, area Area, score int) {
	var lines []line
	if score != 0 {
		lines = plain(fmt.Sprintf("Pontos %d", score), "")
	}
	lines = append(lines, plain(aligned("[Enter] Sair", "[Esc] Continuar")...)...)
	box(c, area, 1, titled("Sair?", lines))
}

// Small troca a tela toda pelo aviso de terminal pequeno.
func Small(c canvas.Canvas, needCols, needRows int) {
	c.Clear()
	cols, rows := c.Size()
	texts := []string{
		"Terminal pequeno",
		fmt.Sprintf("Precisa %dx%d", needCols, needRows),
		fmt.Sprintf("Atual %dx%d", cols, rows),
	}
	for i, text := range texts[:max(min(len(texts), rows-1), 0)] {
		style := Dim
		if i == 0 {
			style = Title
		}
		text = clip(text, cols)
		c.Text((cols-utf8.RuneCountInString(text))/2, i, text, style)
	}
	c.Text(0, rows-1, clip("[q] Sair", cols), Dim)
}

// clip corta o texto para caber em width colunas.
func clip(text string, width int) string {
	if runes := []rune(text); len(runes) > width {
		return string(runes[:max(width, 0)])
	}
	return text
}

// Result é o fim de uma partida.
type Result struct {
	Score   int
	Won     bool
	NewBest bool
}

// GameOver mostra o resultado sobre o jogo, encolhendo conforme o espaço.
func GameOver(c canvas.Canvas, area Area, result Result) {
	cols, rows := c.Size()
	width := area.width(c)
	if rows < 4 || width < 4 {
		c.Text(0, 0, clip("[r] [q]", cols), Dim)
		return
	}
	lines := resultLines(result, width, rows)
	if len(lines)+2 > rows {
		lines = compactResultLines(result, rows)
	}
	box(c, area, 1, lines)
}

// resultLines é o resultado completo, com o título grande na derrota quando há
// espaço.
func resultLines(result Result, width, rows int) []line {
	lines := []line{resultTitle(result), scoreLine(result)}
	if !result.Won && width >= 17 && rows >= 10 {
		lines = []line{{"", tcell.StyleDefault}, {"G A M E", lost}, {"O V E R", lost}, scoreLine(result)}
	}
	// o recorde só entra se ainda couberem as duas teclas e a moldura
	if result.NewBest && len(lines)+5 <= rows {
		lines = append(lines, line{"Novo recorde", Title})
	}
	return append(lines, plain("[r] Recomeçar", "[q] Sair")...)
}

// compactResultLines é o que vai para uma tela baixa: primeiro saem os pontos,
// depois o título.
func compactResultLines(result Result, rows int) []line {
	lines := []line{resultTitle(result)}
	if rows >= 6 {
		lines = append(lines, scoreLine(result))
	}
	lines = append(lines, line{"[r] Recomeçar", Dim}, line{"[q] Sair", Dim})
	if len(lines)+2 > rows {
		lines = lines[1:]
	}
	return lines
}

func resultTitle(result Result) line {
	if result.Won {
		return line{"Vitória", won}
	}
	return line{"Game over", lost}
}

func scoreLine(result Result) line {
	return line{fmt.Sprintf("Pontos %d", result.Score), tcell.StyleDefault}
}

// Item é uma opção do menu.
type Item struct {
	Label, Detail string
}

// Menu desenha a lista centralizada, com o item selected em destaque.
func Menu(c canvas.Canvas, title string, items []Item, selected int) {
	texts := make([]string, len(items))
	for i, item := range items {
		texts[i] = fmt.Sprintf(" %-12s %s ", item.Label, item.Detail)
	}
	// largura igual em todas as linhas: a faixa do selecionado fica inteira
	var lines []line
	for i, text := range aligned(texts...) {
		style := tcell.StyleDefault
		if i == selected {
			style = Selected
		}
		lines = append(lines, line{text, style})
	}
	lines = append(lines, line{"", tcell.StyleDefault}, line{"↑↓ escolhe · enter joga · q sai", Dim})
	box(c, Area{}, 2, titled(title, lines))
}

// Choice é o efeito de um evento sobre o menu.
type Choice int

// Efeitos.
const (
	Choosing Choice = iota
	Chosen
	Cancelled
)

// MenuKey aplica um evento a um menu de count itens e devolve o item
// selecionado depois dele. As setas dão a volta, e os dígitos escolhem direto.
func MenuKey(ev input.Event, selected, count int) (int, Choice) {
	switch ev.Kind {
	case input.Quit, input.Interrupt, input.Esc, input.EOF:
		return selected, Cancelled
	case input.Enter, input.Right:
		return selected, Chosen
	case input.Up:
		return (selected + count - 1) % count, Choosing
	case input.Down:
		return (selected + 1) % count, Choosing
	case input.Char:
		if n := int(ev.Rune - '0'); n >= 1 && n <= min(count, 9) {
			return n - 1, Chosen
		}
	}
	return selected, Choosing
}
