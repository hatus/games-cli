package typer

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui"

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
	canvas := s.canvas
	if !s.fits() {
		tui.TooSmall(canvas, needCols, needRows)
		return
	}
	canvas.Clear()
	if s.state == records {
		s.drawRecords()
		return
	}
	if s.state == done {
		ui.TypingBox(canvas, tui.Area{}, s.result)
		return
	}
	cols, rows := canvas.Size()
	width := min(cols-4, maxWidth)
	x := (cols - width) / 2
	top := max((rows-textLines-5)/2, 0)

	if s.state == typing {
		s.center(top, s.status(), tui.Title())
	} else {
		s.drawOptions(top)
		if s.best.Exists {
			s.center(top+1, fmt.Sprintf("recorde %d ppm", s.best.Points), tui.Dim())
		}
	}
	s.drawText(x, top+3, width)
	// em tela baixa a mensagem sobe, para sobrar a linha das setas e o rodapé
	message := min(top+3+textLines+1, rows-3)
	switch {
	case s.notice != "":
		s.center(message, s.notice, tui.Title())
	case s.state == idle:
		s.center(message, "digite para começar", tui.Dim())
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
	length := func(gap int) (total int) {
		for i := range values {
			total += utf8.RuneCountInString(names[i]) + utf8.RuneCountInString(values[i])
		}
		return total + 2*gap
	}
	gap := 3
	if length(gap) > cols {
		names = []string{"", "", ""} // o espaço entre os valores fica
	}
	x := max(cols-length(gap), 0) / 2
	for i, value := range values {
		s.canvas.Text(x, y, names[i], tui.Dim())
		x += utf8.RuneCountInString(names[i])
		style := tcell.StyleDefault
		if optionField(i) == s.option {
			style = tui.Selected()
		}
		s.canvas.Text(x, y, value, style)
		x += utf8.RuneCountInString(value) + gap
	}
}

// lines quebra o texto em linhas de até width colunas; cada linha são os índices
// das suas palavras. Para na linha que sobra abaixo da palavra atual.
func (t *test) lines(width int) (lines [][]int, current int) {
	used := 0
	for i, word := range t.words {
		size := max(len(word.target), len(word.typed))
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
	word := s.test.words[i]
	cursor := -1
	if i == s.test.current {
		cursor = len(word.typed)
	}
	size := max(len(word.target), len(word.typed))
	for position := range size {
		var letter rune
		var style tcell.Style
		switch {
		case position >= len(word.target):
			letter, style = word.typed[position], wrongStyle
		case position >= len(word.typed):
			letter, style = word.target[position], tui.Dim()
		case word.typed[position] == word.target[position]:
			letter, style = word.target[position], tcell.StyleDefault
		default:
			letter, style = word.target[position], wrongStyle
		}
		// palavra deixada pela metade: o que faltou também é erro
		if i < s.test.current && position >= len(word.typed) {
			style = wrongStyle
		}
		s.canvas.Put(x+position, y, string(letter), style.Reverse(position == cursor))
	}
	if cursor == size {
		s.canvas.Put(x+size, y, " ", tcell.StyleDefault.Reverse(true))
	}
	return x + size
}

// Sem largura para as setas no rodapé, elas vão na linha arrows.
func (s *Session) drawFooter(arrows, y int) {
	cols, _ := s.canvas.Size()
	records := tui.Hint{Key: "Ctrl+R", Label: "recordes"}
	keys := []tui.Hint{{Key: "←→", Label: "opção"}, {Key: "↑↓", Label: "muda"}, {Key: "Tab", Label: "outro texto"}, records, {Key: "Esc", Label: "sai"}}
	if tui.HintsWidth(keys, cols) > cols {
		keys = []tui.Hint{{Key: "←→↑↓", Label: "opções"}, records, {Key: "Esc", Label: "sai"}}
	}
	if tui.HintsWidth(keys, cols) > cols {
		keys = []tui.Hint{records, {Key: "Esc", Label: "sai"}}
		if s.state == idle {
			s.hints(arrows, []tui.Hint{{Key: "←→", Label: "opção"}, {Key: "↑↓", Label: "muda"}})
		}
	}
	if s.state == typing {
		keys = []tui.Hint{{Key: "Tab", Label: "recomeça"}, {Key: "Esc", Label: "cancela"}}
	}
	s.hints(y, keys)
}

// hints centraliza os atalhos na linha y.
func (s *Session) hints(y int, keys []tui.Hint) {
	cols, _ := s.canvas.Size()
	tui.Hints(s.canvas, max(cols-tui.HintsWidth(keys, cols), 0)/2, y, cols, keys)
}
