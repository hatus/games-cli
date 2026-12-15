package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
)

// Medidas comuns aos diálogos.
const (
	dialogWidth = 26 // largura mínima, para as caixas terem o mesmo porte
	minArea     = 18 // área menor que isto não limita a largura
	insideRows  = 10 // a partir daqui a caixa tenta não cobrir a moldura do jogo
)

// row é uma linha de diálogo: um texto, ou um atalho quando key não é vazio.
type row struct {
	key, text string
	short     string // rótulo do atalho quando text não cabe
	style     tcell.Style
}

func say(text string) row         { return row{text: text, style: tcell.StyleDefault} }
func action(key, text string) row { return row{key: key, text: text, style: tcell.StyleDefault} }

// dialog é a caixa de aviso: título na moldura e blocos separados por uma linha
// em branco. Bloco de atalhos fica alinhado à esquerda; os outros, centralizados.
type dialog struct {
	title      string // vazio: sem título
	titleStyle tcell.Style
	sections   [][]row
}

// shape é o que o diálogo ocupa numa tela.
type shape struct {
	width, padding int
	sections       [][]row // com os textos já quebrados
	margin, gap    int     // respiro vertical e entre blocos
}

func (s shape) height() int {
	height := 2 + 2*s.margin + max(len(s.sections)-1, 0)*s.gap
	for _, section := range s.sections {
		height += len(section)
	}
	return height
}

// room é a altura que um diálogo pode ter sem apertar o jogo.
func room(rows int) int {
	if rows >= insideRows {
		return rows - 4
	}
	return rows
}

// shape escolhe largura e respiro. A caixa fica dentro da área do jogo, quebrando
// o texto, para não cortar o painel ao meio; em tela baixa sai primeiro a margem
// vertical, depois o espaço entre os blocos.
func (d dialog) shape(canvas canvas.Canvas, area Area) shape {
	cols, rows := canvas.Size()
	plan := shape{padding: 1, margin: 1, gap: 1}
	limit := max(cols-2, 1)
	if area.Width >= minArea {
		limit = min(limit, area.Width)
	}
	longest := d.longestLine()
	switch {
	case longest+6 <= limit:
		plan.padding = 2
	case longest+4 > limit:
		plan.padding = 0 // atalho comprido: o respiro lateral cede
	}
	want := longest + 2 + 2*plan.padding
	if d.title != "" {
		want = max(want, dialogWidth) // sem título é a contagem: só o conteúdo
	}
	plan.width = min(want, limit)
	plan.sections = d.wrappedSections(max(plan.width-2-2*plan.padding, 1))
	if plan.height() > room(rows) {
		plan.margin = 0
	}
	if plan.height() > room(rows) {
		plan.gap = 0
	}
	return plan
}

// longestLine são as colunas da linha mais comprida, sem quebrar o texto.
func (d dialog) longestLine() int {
	longest := utf8.RuneCountInString(d.title) + 2
	for _, section := range d.sections {
		keys := keyWidth(section)
		for _, item := range section {
			width := utf8.RuneCountInString(item.text)
			if item.key != "" {
				width += keys + 2
			}
			longest = max(longest, width)
		}
	}
	return longest
}

// wrappedSections quebra os textos em linhas de width colunas e descarta os
// blocos que ficam vazios; os atalhos não quebram.
func (d dialog) wrappedSections(width int) [][]row {
	var sections [][]row
	for _, section := range d.sections {
		var out []row
		for _, item := range section {
			if item.key != "" {
				out = append(out, item)
				continue
			}
			for _, text := range wrap(item.text, width) {
				out = append(out, row{text: text, style: item.style})
			}
		}
		if len(out) > 0 {
			sections = append(sections, out)
		}
	}
	return sections
}

func (d dialog) draw(canvas canvas.Canvas, area Area) {
	plan := d.shape(canvas, area)
	x, y, width, height := openPanel(canvas, area, plan.width, plan.height(), d.title, d.titleStyle)
	inner := max(width-2-2*plan.padding, 1)
	left := x + 1 + plan.padding
	line := y + 1 + plan.margin
	last := y + height - 1 // a moldura de baixo
	for _, section := range plan.sections {
		columns := columnsFor(section, inner)
		for _, item := range section {
			if line >= last {
				return
			}
			columns.draw(canvas, item, left, line)
			line++
		}
		line += plan.gap
	}
}

// columns são as medidas de um bloco, que alinham os atalhos dele.
type columns struct {
	inner int // largura útil da caixa
	keys  int // largura da maior tecla
	block int // largura do bloco de atalhos, que vai centralizado
	gap   int // entre a tecla e o rótulo
}

func columnsFor(section []row, inner int) columns {
	sizes := columns{inner: inner, keys: keyWidth(section), gap: 2} // o gap vale no bloco todo
	for _, item := range section {
		if item.key != "" {
			sizes.block = max(sizes.block, sizes.keys+2+utf8.RuneCountInString(item.text))
		}
	}
	sizes.block = min(sizes.block, inner)
	for _, item := range section {
		if item.key != "" && sizes.keys+sizes.gap+utf8.RuneCountInString(item.label(inner-sizes.keys-1)) > inner {
			sizes.gap = 1
		}
	}
	return sizes
}

// draw escreve uma linha do diálogo: texto centralizado, ou tecla e rótulo.
func (c columns) draw(canvas canvas.Canvas, item row, left, line int) {
	if item.key == "" {
		text := clipEllipsis(item.text, c.inner)
		canvas.Text(left+(c.inner-utf8.RuneCountInString(text))/2, line, text, item.style)
		return
	}
	start := left + (c.inner-c.block)/2
	labelWidth := c.inner - c.keys - c.gap
	canvas.Text(start, line, clip(item.key, c.inner), Title)
	canvas.Text(start+c.keys+c.gap, line, clipEllipsis(item.label(labelWidth), labelWidth), item.style)
}

// label é o rótulo do atalho para width colunas.
func (r row) label(width int) string {
	if r.short != "" && utf8.RuneCountInString(r.text) > width {
		return r.short
	}
	return r.text
}

func keyWidth(section []row) (width int) {
	for _, item := range section {
		width = max(width, utf8.RuneCountInString(item.key))
	}
	return width
}

// openPanel abre o lugar de uma caixa, desenha moldura e título e devolve o canto
// (x, y) e o tamanho (boxWidth, boxHeight) com que ela ficou.
//
// A caixa se centraliza na área. Havendo sobra, limpa uma coluna de cada lado,
// sem apagar a moldura da área. Se é quase da largura da tela e alta demais para
// caber dentro do jogo, toma a largura toda. Da largura da tela, apaga também o
// que sobra em volta, para não ficar pedaço de moldura.
func openPanel(canvas canvas.Canvas, area Area, width, height int, title string, style tcell.Style) (x, y, boxWidth, boxHeight int) {
	cols, rows := canvas.Size()
	boxHeight = min(height, rows)
	boxWidth = min(width, cols)
	if rows >= insideRows && boxHeight > room(rows) && cols-boxWidth <= 4 {
		boxWidth = cols
	}
	x = min(max(area.X+area.width(canvas)/2-boxWidth/2, 0), cols-boxWidth)
	y = (rows - boxHeight) / 2
	left, blank := x, boxWidth
	// numa área, a margem só entra se não apagar a moldura dela
	fitsArea := area.Width == 0 || boxWidth+2 <= area.Width
	if cols >= boxWidth+6 && fitsArea {
		left, blank = max(x-1, 0), min(x+boxWidth+1, cols)-max(x-1, 0)
	}
	if boxWidth == cols {
		canvas.Clear()
	}
	for line := y; line < y+boxHeight; line++ {
		canvas.Text(left, line, strings.Repeat(" ", blank), tcell.StyleDefault)
	}
	Frame(canvas, x, y, boxWidth, boxHeight)
	if title != "" && boxWidth > 4 {
		text := clip(" "+title+" ", boxWidth-2)
		canvas.Text(x+(boxWidth-utf8.RuneCountInString(text))/2, y, text, style)
	}
	return x, y, boxWidth, boxHeight
}

// wrap quebra o texto em linhas de até width colunas, entre palavras quando dá.
func wrap(text string, width int) []string {
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(text) {
		if line != "" && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
		for remaining := []rune(line); len(remaining) > width && width > 0; remaining = []rune(line) {
			lines = append(lines, string(remaining[:width]))
			line = string(remaining[width:])
		}
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

// Hint é um atalho do rodapé: a tecla e o que ela faz.
type Hint struct{ Key, Label string }

// Hints escreve atalhos lado a lado, a tecla em destaque; o que
// não couber fica de fora.
func Hints(canvas canvas.Canvas, x, y, width int, hints []Hint) {
	used := 0
	for i, hint := range hints {
		gap := 0
		if i > 0 {
			gap = hintGap(width)
		}
		size := hintSize(hint)
		if used+gap+size > width {
			return
		}
		used += gap
		canvas.Text(x+used, y, hint.Key, Title)
		canvas.Text(x+used+utf8.RuneCountInString(hint.Key)+1, y, hint.Label, Dim)
		used += size
	}
}

// HintsWidth são as colunas que Hints precisa para escrever todos os atalhos numa
// linha de width colunas.
func HintsWidth(hints []Hint, width int) (total int) {
	for _, hint := range hints {
		total += hintSize(hint)
	}
	return total + max(len(hints)-1, 0)*hintGap(width)
}

// hintGap é o espaço entre dois atalhos: menor em linha estreita.
func hintGap(width int) int {
	if width < 30 {
		return 2
	}
	return 3
}

// hintSize é a largura de um atalho: tecla, espaço e ação.
func hintSize(hint Hint) int {
	return utf8.RuneCountInString(hint.Key) + 1 + utf8.RuneCountInString(hint.Label)
}

// clipEllipsis corta o texto para width colunas, marcando o corte com ….
func clipEllipsis(text string, width int) string {
	if utf8.RuneCountInString(text) <= width {
		return text
	}
	if width <= 0 {
		return ""
	}
	return clip(text, width-1) + "…"
}
