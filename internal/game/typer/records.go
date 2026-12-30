package typer

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui"

	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/score"
)

const topShown = 10 // testes na lista da tela de recordes

// recordMeta é o meta de cada recorde: finish grava e a tela de recordes lê.
// WordsOK e WordsWrong zerados: o recorde é anterior à contagem de palavras. O
// `games scores` lê mode, acc, raw e words_*.
type recordMeta struct {
	Mode        string `json:"mode"` // choice.label
	Accuracy    int    `json:"acc"`
	Raw         int    `json:"raw"`
	WordsOK     int    `json:"words_ok"`
	WordsWrong  int    `json:"words_wrong"`
	CharsOK     int    `json:"chars_ok"`
	CharsWrong  int    `json:"chars_wrong"`
	CharsExtra  int    `json:"chars_extra"`
	CharsMissed int    `json:"chars_missed"`
}

type entry struct {
	score.Entry
	meta recordMeta
}

// history é o que a tela de recordes mostra, lido uma vez ao abri-la.
type history struct {
	back          state // a tela de onde se veio
	isUnavailable bool  // sem banco, ou a leitura falhou
	top           []entry
	cursor        int
	count         int
	best          int
	wpm           int // média
	accuracy      int // média
}

func (s *Session) openRecords() {
	view := history{back: s.state, isUnavailable: s.store == nil}
	entries, err := s.store.ByMode(gameName, s.choice.label())
	if err != nil {
		s.warn("typer: os recordes não foram lidos: " + err.Error())
		view.isUnavailable = true
	}
	var wpm, accuracy int
	for i, saved := range entries {
		item := entry{Entry: saved}
		_ = json.Unmarshal([]byte(saved.Meta), &item.meta) // meta ilegível: tudo zero
		wpm += saved.Score
		accuracy += item.meta.Accuracy
		if i < topShown {
			if saved.ID == s.lastID {
				view.cursor = i
			}
			view.top = append(view.top, item)
		}
	}
	if count := len(entries); count > 0 {
		view.count, view.best = count, entries[0].Score
		view.wpm, view.accuracy = (wpm+count/2)/count, (accuracy+count/2)/count
	}
	s.history, s.state = view, records
}

func (s *Session) recordsKey(event input.Event) {
	switch event.Kind {
	case input.Esc:
		s.state = s.history.back
	case input.Up:
		s.history.cursor = max(s.history.cursor-1, 0)
	case input.Down:
		s.history.cursor = max(min(s.history.cursor+1, len(s.history.top)-1), 0)
	}
}

// pack junta as partes com " · " em linhas de até width colunas.
func pack(parts []string, width int) (lines []string) {
	for _, part := range parts {
		last := len(lines) - 1
		if last >= 0 && utf8.RuneCountInString(lines[last])+3+utf8.RuneCountInString(part) <= width {
			lines[last] += " · " + part
			continue
		}
		lines = append(lines, part)
	}
	return lines
}

// details é tudo o que o recorde guardou.
func (e entry) details(width int) []string {
	meta := e.meta
	words := "palavras —"
	if total := meta.WordsOK + meta.WordsWrong; total > 0 {
		words = fmt.Sprintf("palavras %d/%d", meta.WordsOK, total)
	}
	// a data já está na lista; aqui entra só a hora
	_, hour, _ := strings.Cut(score.LocalTime(e.PlayedAt), " ")
	lines := pack([]string{
		fmt.Sprintf("bruto %d", meta.Raw), words,
		fmt.Sprintf("duração %ds", e.DurationS), "às " + hour,
	}, width)
	return append(lines, pack([]string{
		fmt.Sprintf("certas %d", meta.CharsOK), fmt.Sprintf("erradas %d", meta.CharsWrong),
		fmt.Sprintf("a mais %d", meta.CharsExtra), fmt.Sprintf("faltou %d", meta.CharsMissed),
	}, width)...)
}

// drawRecords escreve o título, os totais, a lista, os detalhes do selecionado e
// os atalhos, tudo num bloco alinhado à esquerda. Em tela alta, a lista ganha
// cabeçalho e os blocos, uma linha em branco entre eles.
func (s *Session) drawRecords() {
	cols, rows := s.canvas.Size()
	title := "Recordes · " + s.choice.label()
	if s.history.isUnavailable || s.history.count == 0 {
		s.drawNoRecords(title, rows)
		return
	}
	s.block(s.history.lines(title, min(cols-2, maxWidth), rows), rows-1)
	s.hints(rows-1, []tui.Hint{{Key: "↑↓", Label: "escolhe"}, {Key: "Esc", Label: "volta"}})
}

// drawNoRecords diz por que não há lista a mostrar.
func (s *Session) drawNoRecords(title string, rows int) {
	message := "Nenhum teste neste modo ainda."
	if s.history.isUnavailable {
		message = "Recordes indisponíveis"
	}
	s.center(max(rows/2-2, 0), title, tui.Title())
	s.center(rows/2, message, tui.Dim())
	s.hints(rows-1, []tui.Hint{{Key: "Esc", Label: "volta"}})
}

// summary são os totais do modo, em linhas de até width colunas.
func (h *history) summary(width int) []string {
	tests := fmt.Sprintf("%d testes", h.count)
	if h.count == 1 {
		tests = "1 teste"
	}
	return pack([]string{
		tests, fmt.Sprintf("melhor %d", h.best),
		fmt.Sprintf("média %d ppm", h.wpm), fmt.Sprintf("precisão %d%%", h.accuracy),
	}, width)
}

// listShape é como a lista de recordes cabe na tela.
type listShape struct {
	hasHeader bool
	hasGaps   bool // linha em branco entre os blocos
	visible   int  // quantos recordes aparecem
}

// shapeList divide as room linhas que sobram para os count recordes da lista.
// O cabeçalho só entra se ainda sobrarem duas linhas de lista.
func shapeList(count, room int) listShape {
	shape := listShape{hasHeader: room > min(count, 2)}
	header := 0
	if shape.hasHeader {
		header = 1
	}
	shape.hasGaps = room >= count+header+3
	gaps := 0
	if shape.hasGaps {
		gaps = 3
	}
	shape.visible = max(min(count, room-header-gaps), 1)
	return shape
}

// lines monta o bloco da tela de recordes numa tela de rows linhas.
func (h *history) lines(title string, width, rows int) []styledLine {
	summary := h.summary(width)
	details := h.top[h.cursor].details(width)
	// título, totais, detalhes e atalhos são fixos; a lista fica com o resto
	shape := shapeList(len(h.top), rows-1-len(summary)-len(details)-1)

	var lines []styledLine
	add := func(text string, style tcell.Style) { lines = append(lines, styledLine{text, style}) }
	blank := func() {
		if shape.hasGaps {
			add("", tcell.StyleDefault)
		}
	}
	add(title, tui.Title())
	for _, text := range summary {
		add(text, tui.Dim())
	}
	blank()
	if shape.hasHeader {
		add("   #  ppm  prec  data", tui.Dim())
	}
	first := max(h.cursor-shape.visible+1, 0)
	for i := first; i < first+shape.visible; i++ {
		lines = append(lines, h.listLine(i))
	}
	blank()
	for _, text := range details {
		add(text, tcell.StyleDefault)
	}
	return lines
}

// listLine é a linha do recorde de índice i, marcado se for o do cursor.
func (h *history) listLine(i int) styledLine {
	shown := h.top[i]
	date, _, _ := strings.Cut(score.LocalTime(shown.PlayedAt), " ")
	marker, style := " ", tcell.StyleDefault
	if i == h.cursor {
		marker, style = "▸", tui.Selected()
	}
	text := fmt.Sprintf("%s %2d  %3d  %3d%%  %s", marker, i+1, shown.Score, shown.meta.Accuracy, date)
	return styledLine{text, style}
}

type styledLine struct {
	text  string
	style tcell.Style
}

// block centraliza as linhas, juntas, nas height linhas de cima da tela.
func (s *Session) block(lines []styledLine, height int) {
	cols, _ := s.canvas.Size()
	width := 0
	for _, line := range lines {
		width = max(width, utf8.RuneCountInString(line.text))
	}
	x, y := max(cols-width, 0)/2, max(height-len(lines), 0)/2
	for i, line := range lines {
		s.canvas.Text(x, y+i, line.text, line.style)
	}
}
