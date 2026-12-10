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
	h := 2 + 2*s.margin + max(len(s.sections)-1, 0)*s.gap
	for _, section := range s.sections {
		h += len(section)
	}
	return h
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
func (d dialog) shape(c canvas.Canvas, area Area) shape {
	cols, rows := c.Size()
	s := shape{padding: 1, margin: 1, gap: 1}
	limit := max(cols-2, 1)
	if area.Width >= minArea {
		limit = min(limit, area.Width)
	}
	longest := utf8.RuneCountInString(d.title) + 2
	for _, section := range d.sections {
		keys := keyWidth(section)
		for _, r := range section {
			width := utf8.RuneCountInString(r.text)
			if r.key != "" {
				width += keys + 2
			}
			longest = max(longest, width)
		}
	}
	switch {
	case longest+6 <= limit:
		s.padding = 2
	case longest+4 > limit:
		s.padding = 0 // atalho comprido: o respiro lateral cede
	}
	want := longest + 2 + 2*s.padding
	if d.title != "" {
		want = max(want, dialogWidth) // sem título é a contagem: só o conteúdo
	}
	s.width = min(want, limit)
	inner := max(s.width-2-2*s.padding, 1)
	for _, section := range d.sections {
		var out []row
		for _, r := range section {
			if r.key != "" {
				out = append(out, r)
				continue
			}
			for _, text := range wrap(r.text, inner) {
				out = append(out, row{text: text, style: r.style})
			}
		}
		if len(out) > 0 {
			s.sections = append(s.sections, out)
		}
	}
	if s.height() > room(rows) {
		s.margin = 0
	}
	if s.height() > room(rows) {
		s.gap = 0
	}
	return s
}

func (d dialog) draw(c canvas.Canvas, area Area) {
	s := d.shape(c, area)
	x, y, width, height := openPanel(c, area, s.width, s.height(), d.title, d.titleStyle)
	inner := max(width-2-2*s.padding, 1)
	left := x + 1 + s.padding
	line := y + 1 + s.margin
	last := y + height - 1 // a moldura de baixo
	for _, section := range s.sections {
		keys, block := keyWidth(section), 0
		for _, r := range section {
			if r.key != "" {
				block = max(block, keys+2+utf8.RuneCountInString(r.text))
			}
		}
		block = min(block, inner)
		gap := 2 // o mesmo no bloco todo, para os rótulos alinharem
		for _, r := range section {
			if r.key != "" && keys+gap+utf8.RuneCountInString(r.label(inner-keys-1)) > inner {
				gap = 1
			}
		}
		for _, r := range section {
			if line >= last {
				return
			}
			if r.key == "" {
				text := clipEllipsis(r.text, inner)
				c.Text(left+(inner-utf8.RuneCountInString(text))/2, line, text, r.style)
			} else {
				start := left + (inner-block)/2
				c.Text(start, line, clip(r.key, inner), Title)
				c.Text(start+keys+gap, line, clipEllipsis(r.label(inner-keys-gap), inner-keys-gap), r.style)
			}
			line++
		}
		line += s.gap
	}
}

// label é o rótulo do atalho para width colunas.
func (r row) label(width int) string {
	if r.short != "" && utf8.RuneCountInString(r.text) > width {
		return r.short
	}
	return r.text
}

func keyWidth(section []row) (width int) {
	for _, r := range section {
		width = max(width, utf8.RuneCountInString(r.key))
	}
	return width
}

// openPanel abre o lugar de uma caixa, desenha moldura e título e devolve o canto
// (x, y) e o tamanho (w, h) com que ela ficou.
//
// A caixa se centraliza na área. Havendo sobra, limpa uma coluna de cada lado,
// sem apagar a moldura da área. Se é quase da largura da tela e alta demais para
// caber dentro do jogo, toma a largura toda. Da largura da tela, apaga também o
// que sobra em volta, para não ficar pedaço de moldura.
func openPanel(c canvas.Canvas, area Area, width, height int, title string, style tcell.Style) (x, y, w, h int) {
	cols, rows := c.Size()
	h = min(height, rows)
	w = min(width, cols)
	if rows >= insideRows && h > room(rows) && cols-w <= 4 {
		w = cols
	}
	x = min(max(area.X+area.width(c)/2-w/2, 0), cols-w)
	y = (rows - h) / 2
	left, blank := x, w
	// numa área, a margem só entra se não apagar a moldura dela
	if cols >= w+6 && (area.Width == 0 || w+2 <= area.Width) {
		left, blank = max(x-1, 0), min(x+w+1, cols)-max(x-1, 0)
	}
	if w == cols {
		c.Clear()
	}
	for line := y; line < y+h; line++ {
		c.Text(left, line, strings.Repeat(" ", blank), tcell.StyleDefault)
	}
	Frame(c, x, y, w, h)
	if title != "" && w > 4 {
		text := clip(" "+title+" ", w-2)
		c.Text(x+(w-utf8.RuneCountInString(text))/2, y, text, style)
	}
	return x, y, w, h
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
		for r := []rune(line); len(r) > width && width > 0; r = []rune(line) {
			lines = append(lines, string(r[:width]))
			line = string(r[width:])
		}
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

// Hints escreve atalhos lado a lado ({tecla, ação}), a tecla em destaque; o que
// não couber fica de fora.
func Hints(c canvas.Canvas, x, y, width int, pairs [][2]string) {
	used := 0
	for i, p := range pairs {
		gap := 0
		if i > 0 {
			gap = hintGap(width)
		}
		size := hintSize(p)
		if used+gap+size > width {
			return
		}
		used += gap
		c.Text(x+used, y, p[0], Title)
		c.Text(x+used+utf8.RuneCountInString(p[0])+1, y, p[1], Dim)
		used += size
	}
}

// HintsWidth são as colunas que Hints precisa para escrever todos os pares numa
// linha de width colunas.
func HintsWidth(pairs [][2]string, width int) (total int) {
	for _, p := range pairs {
		total += hintSize(p)
	}
	return total + max(len(pairs)-1, 0)*hintGap(width)
}

// hintGap é o espaço entre dois atalhos: menor em linha estreita.
func hintGap(width int) int {
	if width < 30 {
		return 2
	}
	return 3
}

// hintSize é a largura de um atalho: tecla, espaço e ação.
func hintSize(p [2]string) int {
	return utf8.RuneCountInString(p[0]) + 1 + utf8.RuneCountInString(p[1])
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
