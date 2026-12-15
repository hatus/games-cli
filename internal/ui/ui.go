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

func (a Area) width(canvas canvas.Canvas) int {
	if a.Width == 0 {
		cols, _ := canvas.Size()
		return cols
	}
	return a.Width
}

// Frame desenha uma moldura de cantos arredondados.
func Frame(canvas canvas.Canvas, x, y, width, height int) {
	edge := strings.Repeat("─", max(width-2, 0))
	canvas.Text(x, y, "╭"+edge+"╮", Border)
	canvas.Text(x, y+height-1, "╰"+edge+"╯", Border)
	for row := y + 1; row < y+height-1; row++ {
		canvas.Put(x, row, "│", Border)
		canvas.Put(x+width-1, row, "│", Border)
	}
}

// PauseBox é a caixa de pausa; na pausa por foco o p também retoma.
func PauseBox(canvas canvas.Canvas, area Area, byFocus bool) {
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
	}}.draw(canvas, area)
}

// CountdownBox é a contagem antes do início ou da retomada.
func CountdownBox(canvas canvas.Canvas, area Area, seconds int, starting bool) {
	label := "Retoma em"
	if starting {
		label = "Começa em"
	}
	dialog{sections: [][]row{{say(fmt.Sprintf("%s %d", label, seconds))}}}.draw(canvas, area)
}

// HelpBox mostra os atalhos em duas colunas. No menor terminal (22x12) toma a
// tela toda, menos a última linha, e o rodapé continua à vista.
func HelpBox(canvas canvas.Canvas, area Area) {
	dialog{title: "Atalhos", titleStyle: Title, sections: [][]row{{
		action("↑↓←→", "mover"), action("wasd", "mover"), action("hjkl", "mover"),
		action("p/<space>", "pausa"), action("P", "só pausa"), action("c", "config"),
		action("q", "sair"), action("Ctrl+C", "sai já"), action("?/Esc", "fecha"),
	}}}.draw(canvas, area)
}

// QuitBox confirma a saída no meio da partida. Sem pontos, não os mostra; canSave
// diz que eles vão para os recordes.
func QuitBox(canvas canvas.Canvas, area Area, score int, canSave bool) {
	var info []row
	switch {
	case score == 0:
	case !canSave:
		info = []row{say(fmt.Sprintf("Pontos %d", score))}
	case score == 1:
		info = []row{say("1 ponto será salvo.")}
	default:
		info = []row{say(fmt.Sprintf("%d pontos serão salvos.", score))}
	}
	dialog{title: "Sair?", titleStyle: Title, sections: [][]row{
		info, {action("Enter", "Sair"), action("Esc", "Voltar"), action("p/<space>", "Voltar")},
	}}.draw(canvas, area)
}

// TooSmall troca a tela toda pelo aviso de terminal pequeno; extra são os atalhos
// que valem ali além do q.
func TooSmall(canvas canvas.Canvas, needCols, needRows int, extra ...Hint) {
	canvas.Clear()
	cols, rows := canvas.Size()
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
		canvas.Text((cols-utf8.RuneCountInString(text))/2, i, text, style)
	}
	Hints(canvas, 0, rows-1, cols, append([]Hint{{Key: "q", Label: "sair"}}, extra...))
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
func GameOver(canvas canvas.Canvas, area Area, result Result) {
	cols, rows := canvas.Size()
	if rows < 4 || area.width(canvas) < 4 {
		canvas.Text(0, 0, clip("r q", cols), Dim)
		return
	}
	if !result.Won {
		big := bigGameOver(result)
		if area.width(canvas) >= 17 && big.shape(canvas, area).height() <= room(rows) {
			big.draw(canvas, area)
			return
		}
	}
	options := compactGameOver(result)
	content := options[0]
	for _, option := range options {
		content = option
		if content.shape(canvas, area).height() <= room(rows) {
			break
		}
	}
	content.draw(canvas, area)
}

// summary são os pontos e, se houver, o aviso de recorde.
func (r Result) summary() []row {
	rows := []row{say(fmt.Sprintf("Pontos %d", r.Score))}
	if r.NewBest {
		rows = append(rows, row{text: "Novo recorde!", style: Title})
	}
	return rows
}

// keys são os atalhos do fim de jogo.
func (r Result) keys() []row {
	again, quit := action("r", "Recomeçar"), action("q", "Sair")
	if r.Config {
		return []row{again, action("c", "Configurações"), quit}
	}
	return []row{again, quit}
}

// bigGameOver é o fim de jogo com o GAME OVER grande, sem título.
func bigGameOver(result Result) dialog {
	banner := []row{{text: "G A M E", style: lost}, {text: "O V E R", style: lost}}
	return dialog{sections: [][]row{banner, result.summary(), result.keys()}}
}

// compactGameOver são os fins de jogo com título, do mais completo ao menor.
func compactGameOver(result Result) []dialog {
	title, style := "Game over", lost
	if result.Won {
		title, style = "Vitória", won
	}
	full, points := result.summary(), result.summary()[:1]
	short := []row{action("r", "Recomeçar"), action("q", "Sair")}
	var options []dialog
	for _, sections := range [][][]row{{full, result.keys()}, {points, result.keys()}, {points, short}, {nil, short}} {
		options = append(options, dialog{title: title, titleStyle: style, sections: sections})
	}
	return options
}

// Item é uma opção do menu.
type Item struct {
	Label, Detail string
}

// Atalhos do menu: os inteiros e os de tela estreita.
var (
	menuKeys      = []Hint{{Key: "↑↓", Label: "escolhe"}, {Key: "Enter/→", Label: "joga"}, {Key: "1-9", Label: "direto"}, {Key: "q/Esc", Label: "sai"}}
	menuShortKeys = []Hint{{Key: "Enter", Label: "ok"}, {Key: "q/Esc", Label: "sai"}}
)

// Menu desenha a lista centralizada, com o item selected em destaque.
func Menu(canvas canvas.Canvas, title string, items []Item, selected int) {
	cols, rows := canvas.Size()
	texts, longest := menuTexts(items)
	padding := 0
	if cols >= 30 {
		padding = 2
	}
	width := min(max(longest, HintsWidth(menuKeys, cols))+2+2*padding, cols)
	margin := 1
	if len(items)+5 > rows { // lista, linha em branco, atalhos e moldura
		margin = 0
	}
	x, y, width, height := openPanel(canvas, Area{}, width, len(items)+3+3*margin, title, Title)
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
		canvas.Text(left+(inner-utf8.RuneCountInString(text))/2, line, text, style)
		line++
	}
	line += margin
	if line < y+height-1 {
		menuHints(canvas, left, line, inner)
	}
}

// menuTexts são as linhas do menu e a largura da maior.
func menuTexts(items []Item) (texts []string, longest int) {
	texts = make([]string, len(items))
	for i, item := range items {
		texts[i] = fmt.Sprintf(" %-12s %s ", item.Label, item.Detail)
		longest = max(longest, utf8.RuneCountInString(texts[i]))
	}
	return texts, longest
}

// menuHints centraliza os atalhos do menu nas inner colunas a partir de left.
func menuHints(canvas canvas.Canvas, left, line, inner int) {
	keys := menuKeys
	if HintsWidth(keys, inner) > inner {
		keys = menuShortKeys
	}
	Hints(canvas, left+max(inner-HintsWidth(keys, inner), 0)/2, line, inner, keys)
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
func MenuKey(event input.Event, selected, count int) (int, Choice) {
	switch event.Kind {
	case input.Quit, input.Interrupt, input.Esc, input.EOF:
		return selected, Cancelled
	case input.Enter, input.Right:
		return selected, Chosen
	case input.Up:
		return (selected + count - 1) % count, Choosing
	case input.Down:
		return (selected + 1) % count, Choosing
	case input.Char:
		if digit := int(event.Rune - '0'); digit >= 1 && digit <= min(count, 9) {
			return digit - 1, Chosen
		}
	}
	return selected, Choosing
}
