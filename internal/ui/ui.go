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

// PauseBox é a caixa de pausa; na pausa por foco o p também retoma.
func PauseBox(c canvas.Canvas, area Area, byFocus bool) {
	title := "Pausa"
	var info []row
	if byFocus {
		title, info = "Sem foco", []row{say("Volte ao terminal para continuar.")}
	}
	dialog{title: title, titleStyle: Title, sections: [][]row{
		info, {
			action("p/<space>", "Voltar"),
			{key: "c", text: "Configurações", short: "Config", style: tcell.StyleDefault},
			action("?", "Atalhos"),
			action("q", "Sair"),
		},
	}}.draw(c, area)
}

// CountdownBox é a contagem antes do início ou da retomada.
func CountdownBox(c canvas.Canvas, area Area, seconds int, starting bool) {
	label := "Retoma em"
	if starting {
		label = "Começa em"
	}
	dialog{sections: [][]row{{say(fmt.Sprintf("%s %d", label, seconds))}}}.draw(c, area)
}

// HelpBox mostra os atalhos em duas colunas. No menor terminal (22x12) toma a
// tela toda, menos a última linha, e o rodapé continua à vista.
func HelpBox(c canvas.Canvas, area Area) {
	dialog{title: "Atalhos", titleStyle: Title, sections: [][]row{{
		action("↑↓←→", "mover"), action("wasd", "mover"), action("hjkl", "mover"),
		action("p/<space>", "pausa"), action("P", "só pausa"), action("c", "config"),
		action("q", "sair"), action("Ctrl+C", "sai já"), action("?/Esc", "fecha"),
	}}}.draw(c, area)
}

// QuitBox confirma a saída no meio da partida. Sem pontos, não os mostra; saved
// diz que eles vão para os recordes.
func QuitBox(c canvas.Canvas, area Area, score int, saved bool) {
	var info []row
	switch {
	case score == 0:
	case !saved:
		info = []row{say(fmt.Sprintf("Pontos %d", score))}
	case score == 1:
		info = []row{say("1 ponto será salvo.")}
	default:
		info = []row{say(fmt.Sprintf("%d pontos serão salvos.", score))}
	}
	dialog{title: "Sair?", titleStyle: Title, sections: [][]row{
		info, {action("Enter", "Sair"), action("Esc", "Voltar"), action("p/<space>", "Voltar")},
	}}.draw(c, area)
}

// Small troca a tela toda pelo aviso de terminal pequeno; extra são os atalhos
// que valem ali além do q.
func Small(c canvas.Canvas, needCols, needRows int, extra ...[2]string) {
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
	Hints(c, 0, rows-1, cols, append([][2]string{{"q", "sair"}}, extra...))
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
	Config  bool // o jogo tem configurações: mostra o atalho c se sobrar altura
}

// GameOver mostra o resultado sobre o jogo. Com altura, o GAME OVER vai grande;
// sem ela vira o título, e depois saem o recorde, o atalho das configurações e os
// pontos.
func GameOver(c canvas.Canvas, area Area, result Result) {
	cols, rows := c.Size()
	if rows < 4 || area.width(c) < 4 {
		c.Text(0, 0, clip("r q", cols), Dim)
		return
	}
	points := say(fmt.Sprintf("Pontos %d", result.Score))
	var record []row
	if result.NewBest {
		record = []row{{text: "Novo recorde!", style: Title}}
	}
	again, quit := action("r", "Recomeçar"), action("q", "Sair")
	keys := []row{again, quit}
	if result.Config {
		keys = []row{again, action("c", "Configurações"), quit}
	}
	title, style := "Game over", lost
	if result.Won {
		title, style = "Vitória", won
	}

	full := append([]row{points}, record...)
	if !result.Won {
		big := dialog{sections: [][]row{{{text: "G A M E", style: lost}, {text: "O V E R", style: lost}}, full, keys}}
		if area.width(c) >= 17 && big.shape(c, area).height() <= room(rows) {
			big.draw(c, area)
			return
		}
	}
	var d dialog
	for _, option := range [][2][]row{
		{full, keys},
		{{points}, keys},
		{{points}, {again, quit}},
		{nil, {again, quit}},
	} {
		d = dialog{title: title, titleStyle: style, sections: [][]row{option[0], option[1]}}
		if d.shape(c, area).height() <= room(rows) {
			break
		}
	}
	d.draw(c, area)
}

// Item é uma opção do menu.
type Item struct {
	Label, Detail string
}

// Atalhos do menu: os inteiros e os de tela estreita.
var (
	menuKeys      = [][2]string{{"↑↓", "escolhe"}, {"Enter/→", "joga"}, {"1-9", "direto"}, {"q/Esc", "sai"}}
	menuShortKeys = [][2]string{{"Enter", "ok"}, {"q/Esc", "sai"}}
)

// Menu desenha a lista centralizada, com o item selected em destaque.
func Menu(c canvas.Canvas, title string, items []Item, selected int) {
	cols, rows := c.Size()
	texts := make([]string, len(items))
	longest := 0
	for i, item := range items {
		texts[i] = fmt.Sprintf(" %-12s %s ", item.Label, item.Detail)
		longest = max(longest, utf8.RuneCountInString(texts[i]))
	}
	padding := 0
	if cols >= 30 {
		padding = 2
	}
	width := min(max(longest, HintsWidth(menuKeys, cols))+2+2*padding, cols)
	margin := 1
	if len(items)+5 > rows { // lista, linha em branco, atalhos e moldura
		margin = 0
	}
	x, y, width, height := openPanel(c, Area{}, width, len(items)+3+3*margin, title, Title)
	left, inner := x+1+padding, max(width-2-2*padding, 1)
	line := y + 1 + margin
	for i, text := range texts {
		if line >= y+height-1 {
			return
		}
		style := tcell.StyleDefault
		if i == selected {
			style = Selected
		}
		// largura igual em todas as linhas: a faixa do selecionado fica inteira
		text = clipEllipsis(text, min(longest, inner))
		text += strings.Repeat(" ", max(min(longest, inner)-utf8.RuneCountInString(text), 0))
		c.Text(left+(inner-utf8.RuneCountInString(text))/2, line, text, style)
		line++
	}
	line += margin
	if line < y+height-1 {
		keys := menuKeys
		if HintsWidth(keys, inner) > inner {
			keys = menuShortKeys
		}
		Hints(c, left+max(inner-HintsWidth(keys, inner), 0)/2, line, inner, keys)
	}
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
