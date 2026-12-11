package typer

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/ui"
)

const (
	maxWidth  = 72 // colunas do texto
	textLines = 3
)

// o sublinhado mostra o erro também sem cor (NO_COLOR)
var wrongStyle = tcell.StyleDefault.Foreground(tcell.PaletteColor(167)).Underline(true)

// Draw desenha o quadro inteiro; quem chama dá o Show.
func (s *Session) Draw() {
	c := s.canvas
	if !s.fits() {
		ui.Small(c, needCols, needRows)
		return
	}
	c.Clear()
	if s.state == records {
		s.drawRecords()
		return
	}
	if s.state == done {
		ui.TypingBox(c, ui.Area{}, s.result)
		return
	}
	cols, rows := c.Size()
	width := min(cols-4, maxWidth)
	x := (cols - width) / 2
	top := max((rows-textLines-5)/2, 0)

	if s.state == typing {
		s.center(top, s.status(), ui.Title)
	} else {
		s.drawOptions(top)
		if s.hasBest {
			s.center(top+1, fmt.Sprintf("recorde %d ppm", s.best), ui.Dim)
		}
	}
	s.drawText(x, top+3, width)
	// em tela baixa a mensagem sobe, para sobrar a linha das setas e o rodapé
	message := min(top+3+textLines+1, rows-3)
	switch {
	case s.notice != "":
		s.center(message, s.notice, ui.Title)
	case s.state == idle:
		s.center(message, "digite para começar", ui.Dim)
	}
	s.drawFooter(message+1, rows-1)
}

func (s *Session) center(y int, text string, style tcell.Style) {
	cols, _ := s.canvas.Size()
	s.canvas.Text(max(cols-utf8.RuneCountInString(text), 0)/2, y, text, style)
}

// status é o que falta e a velocidade até aqui.
func (s *Session) status() string {
	elapsed := s.now().Sub(s.start)
	wpm := 0
	if elapsed >= time.Second { // antes disso o número salta
		wpm, _, _ = s.test.stats(elapsed)
	}
	left := fmt.Sprintf("%d/%d", s.test.current, s.test.limit)
	if s.choice.mode == modeTime {
		// arredonda para cima: 0s só no fim
		left = fmt.Sprintf("%ds", int((s.deadline().Sub(s.now())+time.Second-1)/time.Second))
	}
	return fmt.Sprintf("%s · %d ppm", left, wpm)
}

// drawOptions escreve as opções numa linha, com os nomes quando cabem.
func (s *Session) drawOptions(y int) {
	amountName := "duração"
	if s.choice.mode == modeWords {
		amountName = "total"
	}
	names := []string{"idioma ", "modo ", amountName + " "}
	values := []string{s.choice.languageName(), s.choice.modeName(), s.choice.amount()}

	cols, _ := s.canvas.Size()
	length := func(gap int) (n int) {
		for i := range values {
			n += utf8.RuneCountInString(names[i]) + utf8.RuneCountInString(values[i])
		}
		return n + 2*gap
	}
	gap := 3
	if length(gap) > cols {
		names = []string{"", "", ""} // o espaço entre os valores fica
	}
	x := max(cols-length(gap), 0) / 2
	for i, value := range values {
		s.canvas.Text(x, y, names[i], ui.Dim)
		x += utf8.RuneCountInString(names[i])
		style := tcell.StyleDefault
		if i == s.option {
			style = ui.Selected
		}
		s.canvas.Text(x, y, value, style)
		x += utf8.RuneCountInString(value) + gap
	}
}

// lines quebra o texto em linhas de até width colunas; cada linha são os índices
// das suas palavras. Para na linha que sobra abaixo da palavra atual.
func (t *test) lines(width int) (lines [][]int, current int) {
	used := 0
	for i, w := range t.words {
		size := max(len(w.target), len(w.typed))
		if len(lines) == 0 || used+1+size > width {
			if len(lines) >= current+textLines && i > t.current {
				break
			}
			lines = append(lines, nil)
			used = size
		} else {
			used += 1 + size
		}
		lines[len(lines)-1] = append(lines[len(lines)-1], i)
		if i == t.current {
			current = len(lines) - 1
		}
	}
	return lines, current
}

// drawText mostra três linhas, com a da palavra atual no meio depois da primeira.
func (s *Session) drawText(x, y, width int) {
	lines, current := s.test.lines(width)
	first := max(current-1, 0)
	for row, line := range lines[first:min(first+textLines, len(lines))] {
		col := x
		for _, i := range line {
			col = s.drawWord(col, y+row, i) + 1
		}
	}
}

// drawWord escreve a palavra i e devolve a coluna seguinte. O cursor é a próxima
// letra, ou o espaço depois da palavra.
func (s *Session) drawWord(x, y, i int) int {
	w := s.test.words[i]
	cursor := -1
	if i == s.test.current {
		cursor = len(w.typed)
	}
	size := max(len(w.target), len(w.typed))
	for n := range size {
		var r rune
		var style tcell.Style
		switch {
		case n >= len(w.target):
			r, style = w.typed[n], wrongStyle
		case n >= len(w.typed):
			r, style = w.target[n], ui.Dim
		case w.typed[n] == w.target[n]:
			r, style = w.target[n], tcell.StyleDefault
		default:
			r, style = w.target[n], wrongStyle
		}
		// palavra deixada pela metade: o que faltou também é erro
		if i < s.test.current && n >= len(w.typed) {
			style = wrongStyle
		}
		s.canvas.Put(x+n, y, string(r), style.Reverse(n == cursor))
	}
	if cursor == size {
		s.canvas.Put(x+size, y, " ", tcell.StyleDefault.Reverse(true))
	}
	return x + size
}

// Sem largura para as setas no rodapé, elas vão na linha arrows.
func (s *Session) drawFooter(arrows, y int) {
	cols, _ := s.canvas.Size()
	records := [2]string{"Ctrl+R", "recordes"}
	keys := [][2]string{{"←→", "opção"}, {"↑↓", "muda"}, {"Tab", "outro texto"}, records, {"Esc", "sai"}}
	if ui.HintsWidth(keys, cols) > cols {
		keys = [][2]string{{"←→↑↓", "opções"}, records, {"Esc", "sai"}}
	}
	if ui.HintsWidth(keys, cols) > cols {
		keys = [][2]string{records, {"Esc", "sai"}}
		if s.state == idle {
			s.hints(arrows, [][2]string{{"←→", "opção"}, {"↑↓", "muda"}})
		}
	}
	if s.state == typing {
		keys = [][2]string{{"Tab", "recomeça"}, {"Esc", "cancela"}}
	}
	s.hints(y, keys)
}

// hints centraliza os atalhos na linha y.
func (s *Session) hints(y int, keys [][2]string) {
	cols, _ := s.canvas.Size()
	ui.Hints(s.canvas, max(cols-ui.HintsWidth(keys, cols), 0)/2, y, cols, keys)
}
