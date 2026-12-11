package typer

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/ui"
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
	back        state // a tela de onde se veio
	unavailable bool  // sem banco, ou a leitura falhou
	top         []entry
	cursor      int
	count       int
	best        int
	wpm         int // média
	accuracy    int // média
}

func (s *Session) openRecords() {
	h := history{back: s.state, unavailable: s.store == nil}
	entries, err := s.store.Of(gameName, s.choice.label())
	if err != nil {
		s.warn("typer: os recordes não foram lidos: " + err.Error())
		h.unavailable = true
	}
	var wpm, accuracy int
	for i, e := range entries {
		item := entry{Entry: e}
		_ = json.Unmarshal([]byte(e.Meta), &item.meta) // meta ilegível: tudo zero
		wpm += e.Score
		accuracy += item.meta.Accuracy
		if i < topShown {
			if e.ID == s.lastID {
				h.cursor = i
			}
			h.top = append(h.top, item)
		}
	}
	if n := len(entries); n > 0 {
		h.count, h.best = n, entries[0].Score
		h.wpm, h.accuracy = (wpm+n/2)/n, (accuracy+n/2)/n
	}
	s.history, s.state = h, records
}

func (s *Session) recordsKey(ev input.Event) {
	switch ev.Kind {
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
	m := e.meta
	words := "palavras —"
	if total := m.WordsOK + m.WordsWrong; total > 0 {
		words = fmt.Sprintf("palavras %d/%d", m.WordsOK, total)
	}
	// a data já está na lista; aqui entra só a hora
	_, hour, _ := strings.Cut(score.LocalTime(e.PlayedAt), " ")
	lines := pack([]string{
		fmt.Sprintf("bruto %d", m.Raw), words,
		fmt.Sprintf("duração %ds", e.DurationS), "às " + hour,
	}, width)
	return append(lines, pack([]string{
		fmt.Sprintf("certas %d", m.CharsOK), fmt.Sprintf("erradas %d", m.CharsWrong),
		fmt.Sprintf("a mais %d", m.CharsExtra), fmt.Sprintf("faltou %d", m.CharsMissed),
	}, width)...)
}

// drawRecords escreve o título, os totais, a lista, os detalhes do selecionado e
// os atalhos, tudo num bloco alinhado à esquerda. Em tela alta, a lista ganha
// cabeçalho e os blocos, uma linha em branco entre eles.
func (s *Session) drawRecords() {
	h := &s.history
	cols, rows := s.canvas.Size()
	width := min(cols-2, maxWidth)
	title := "Recordes · " + s.choice.label()

	if h.unavailable || h.count == 0 {
		message := "Nenhum teste neste modo ainda."
		if h.unavailable {
			message = "Recordes indisponíveis"
		}
		s.center(max(rows/2-2, 0), title, ui.Title)
		s.center(rows/2, message, ui.Dim)
		s.hints(rows-1, [][2]string{{"Esc", "volta"}})
		return
	}

	tests := fmt.Sprintf("%d testes", h.count)
	if h.count == 1 {
		tests = "1 teste"
	}
	summary := pack([]string{
		tests, fmt.Sprintf("melhor %d", h.best),
		fmt.Sprintf("média %d ppm", h.wpm), fmt.Sprintf("precisão %d%%", h.accuracy),
	}, width)
	details := h.top[h.cursor].details(width)

	// título, totais, detalhes e atalhos são fixos; a lista fica com o resto, e o
	// cabeçalho só entra se ainda sobrarem duas linhas de lista
	room := rows - 1 - len(summary) - len(details) - 1
	header := 0
	if room > min(len(h.top), 2) {
		header = 1
	}
	gap := 0
	if room >= len(h.top)+header+3 {
		gap = 1
	}
	visible := max(min(len(h.top), room-header-3*gap), 1)
	first := max(h.cursor-visible+1, 0)

	var lines []styledLine
	add := func(text string, style tcell.Style) { lines = append(lines, styledLine{text, style}) }
	blank := func() {
		if gap > 0 {
			add("", tcell.StyleDefault)
		}
	}
	add(title, ui.Title)
	for _, text := range summary {
		add(text, ui.Dim)
	}
	blank()
	if header > 0 {
		add("   #  ppm  prec  data", ui.Dim)
	}
	for i := first; i < first+visible; i++ {
		e := h.top[i]
		date, _, _ := strings.Cut(score.LocalTime(e.PlayedAt), " ")
		marker, style := " ", tcell.StyleDefault
		if i == h.cursor {
			marker, style = "▸", ui.Selected
		}
		add(fmt.Sprintf("%s %2d  %3d  %3d%%  %s", marker, i+1, e.Score, e.meta.Accuracy, date), style)
	}
	blank()
	for _, text := range details {
		add(text, tcell.StyleDefault)
	}
	s.block(lines, rows-1)
	s.hints(rows-1, [][2]string{{"↑↓", "escolhe"}, {"Esc", "volta"}})
}

type styledLine struct {
	text  string
	style tcell.Style
}

// block centraliza as linhas, juntas, nas height linhas de cima da tela.
func (s *Session) block(lines []styledLine, height int) {
	cols, _ := s.canvas.Size()
	width := 0
	for _, l := range lines {
		width = max(width, utf8.RuneCountInString(l.text))
	}
	x, y := max(cols-width, 0)/2, max(height-len(lines), 0)/2
	for i, l := range lines {
		s.canvas.Text(x, y+i, l.text, l.style)
	}
}
