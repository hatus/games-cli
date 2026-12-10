package ui

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/input"
)

// SettingKind é o controle de uma linha das configurações.
type SettingKind int

// Controles.
const (
	ToggleKind SettingKind = iota // bool: [x]
	RangeKind                     // int entre Min e Max, com barra
	ChoiceKind                    // string, uma de Options
)

// SettingRow descreve uma linha. Short é o rótulo para tela estreita.
type SettingRow struct {
	Key, Label, Short, Hint string
	Kind                    SettingKind
	Min, Max                int
	Options                 []string
}

// Settings é o diálogo de configurações: as linhas, os valores em edição, o
// cursor e a rolagem. Quem o abre cuida de gravar.
type Settings struct {
	Rows   []SettingRow
	Values map[string]any
	// OnChange é chamado depois que a pessoa muda um valor; pode ajustar outros
	// valores e as linhas. Pode ser nil.
	OnChange func(key string)
	Note     string // aviso do rodapé
	Error    string // no lugar do aviso, em destaque

	cursor, offset int
}

// SettingsResult é o efeito de um evento sobre o diálogo.
type SettingsResult int

// Efeitos.
const (
	SettingsEditing SettingsResult = iota
	SettingsSave
	SettingsCancel
)

const (
	pageStep = 10
	maxBar   = 14
	minBar   = 4
	minCols  = 22
	minRows  = 8
)

// Selected devolve a linha sob o cursor.
func (s *Settings) Selected() SettingRow { return s.Rows[s.cursor] }

// Key aplica um evento ao diálogo.
func (s *Settings) Key(ev input.Event) SettingsResult {
	row := s.Selected()
	switch ev.Kind {
	case input.Enter:
		return SettingsSave
	case input.Esc, input.Quit:
		return SettingsCancel
	case input.Up:
		s.cursor = (s.cursor + len(s.Rows) - 1) % len(s.Rows)
	case input.Down:
		s.cursor = (s.cursor + 1) % len(s.Rows)
	case input.Left:
		s.step(row, -1)
	case input.Right:
		s.step(row, 1)
	case input.PageUp:
		if row.Kind == RangeKind {
			s.step(row, pageStep)
		}
	case input.PageDown:
		if row.Kind == RangeKind {
			s.step(row, -pageStep)
		}
	case input.Home:
		if row.Kind == RangeKind {
			s.set(row.Key, row.Min)
		}
	case input.End:
		if row.Kind == RangeKind {
			s.set(row.Key, row.Max)
		}
	case input.PauseToggle:
		if row.Kind != RangeKind {
			s.step(row, 1)
		}
	}
	return SettingsEditing
}

// step muda o valor da linha: soma delta, alterna ou passa para a outra opção.
func (s *Settings) step(row SettingRow, delta int) {
	switch row.Kind {
	case ToggleKind:
		on, _ := s.Values[row.Key].(bool)
		s.set(row.Key, !on)
	case RangeKind:
		n, _ := s.Values[row.Key].(int)
		s.set(row.Key, min(max(n+delta, row.Min), row.Max))
	case ChoiceKind:
		text, _ := s.Values[row.Key].(string)
		i := max(slices.Index(row.Options, text), 0)
		n := len(row.Options)
		s.set(row.Key, row.Options[((i+delta)%n+n)%n])
	}
}

func (s *Settings) set(key string, value any) {
	if s.Values[key] == value {
		return
	}
	s.Values[key] = value
	s.Error = ""
	if s.OnChange != nil {
		s.OnChange(key)
		s.cursor = min(s.cursor, len(s.Rows)-1)
	}
}

// SettingsFits diz se o diálogo pode ser desenhado na tela.
func SettingsFits(c canvas.Canvas) bool {
	cols, rows := c.Size()
	return cols >= minCols && rows >= minRows
}

// SettingsNeed são as colunas e linhas mínimas do diálogo.
func SettingsNeed() (cols, rows int) { return minCols, minRows }

// layout é o que acompanha a lista; sai aos poucos quando a tela é baixa.
type layout struct {
	margin      bool
	nav         int // linhas de navegação: 2 com as setas, 1 só a da linha atual
	hint, rules bool
}

var layouts = []layout{
	{margin: true, nav: 2, hint: true, rules: true},
	{nav: 2, hint: true, rules: true},
	{nav: 1, hint: true, rules: true},
	{nav: 1, hint: true},
	{hint: true, rules: true},
	{nav: 1, rules: true},
	{rules: true},
	{nav: 1},
	{},
}

// SettingsBox desenha o diálogo no meio da tela em três blocos: a lista, o aviso
// com a dica e as teclas. Com mais itens que linhas, a lista rola para manter o
// cursor à vista.
func SettingsBox(c canvas.Canvas, s *Settings) {
	cols, rows := c.Size()
	g := s.measure(cols)
	text := s.info(g.inner)
	shown := chooseLayout(len(s.Rows), rows-2, len(text.status), len(text.hint))
	if !shown.hint {
		text.hint = nil
	}
	extra := shown.extra(len(text.status), len(text.hint))
	visible := max(min(len(s.Rows), rows-2-extra), 1)
	s.scroll(visible)

	x, y, width, height := openPanel(c, Area{}, g.width, visible+extra+2, "Configurações", Title)
	w := &writer{
		c: c, x: x, left: x + 1 + g.padding, width: width, inner: g.inner,
		line: y + 1, bottom: y + height - 1, rules: shown.rules,
	}
	if shown.margin {
		w.line++
	}
	s.drawList(w, visible, g)
	text.draw(w)
	w.rule()
	s.drawKeys(w, shown.nav)
}

// geometry são as medidas horizontais do diálogo.
type geometry struct{ width, padding, inner, label, bar int }

// measure usa a largura do conteúdo com a barra inteira, ou o que a tela der.
func (s *Settings) measure(cols int) (g geometry) {
	for _, row := range s.Rows {
		g.label = max(g.label, utf8.RuneCountInString(row.Label))
	}
	want := 2 + g.label + 1 + maxBar + 7
	limit := cols
	if cols >= 30 {
		g.padding, limit = 1, cols-2
	}
	if want+6 <= limit {
		g.padding = 2
	}
	g.width = min(want+2+2*g.padding, limit)
	g.inner = g.width - 2 - 2*g.padding
	g.bar = min(g.inner-2-g.label-1-7, maxBar)
	if g.bar < minBar {
		g.bar = 0
	}
	return g
}

// info é o texto abaixo da lista, já quebrado: a dica e o aviso (ou o erro).
type info struct {
	hint, status []string
	statusStyle  tcell.Style
}

func (s *Settings) info(width int) info {
	text := info{statusStyle: Title}
	status := s.Note
	if s.Error != "" {
		status, text.statusStyle = s.Error, lost
	}
	if status != "" {
		text.status = wrap(status, width)
	}
	if hint := s.Selected().Hint; hint != "" {
		text.hint = wrap(hint, width)
	}
	return text
}

// draw escreve o bloco, se houver o que dizer.
func (i info) draw(w *writer) {
	if len(i.hint)+len(i.status) == 0 {
		return
	}
	w.rule()
	for _, text := range i.hint {
		w.put(text, Dim)
	}
	for _, text := range i.status {
		w.put(text, i.statusStyle)
	}
}

// extra são as linhas que o layout ocupa além da lista, fora a moldura.
func (l layout) extra(status, hint int) int {
	text := status
	if l.hint {
		text += hint
	}
	n := text + 1 + l.nav // o 1 são as teclas de salvar
	if l.margin {
		n += 2
	}
	if l.rules {
		n++
		if text > 0 {
			n++
		}
	}
	return n
}

// chooseLayout é o primeiro layout em que a lista inteira cabe em room linhas; se
// nenhum, o mais enxuto.
func chooseLayout(items, room, status, hint int) (shown layout) {
	for _, l := range layouts {
		if shown = l; items+l.extra(status, hint) <= room {
			break
		}
	}
	return shown
}

// scroll move a janela da lista para o cursor ficar à vista.
func (s *Settings) scroll(visible int) {
	s.offset = min(max(s.offset, s.cursor-visible+1), s.cursor)
	s.offset = max(min(s.offset, len(s.Rows)-visible), 0)
}

// writer escreve linha a linha dentro da caixa, sem passar da moldura de baixo.
type writer struct {
	c            canvas.Canvas
	x, left      int // a moldura e o começo do texto
	width, inner int // da caixa e do texto
	line, bottom int
	rules        bool
}

func (w *writer) put(text string, style tcell.Style) {
	if w.line < w.bottom {
		w.c.Text(w.left, w.line, text, style)
	}
	w.line++
}

// rule separa os blocos, quando o layout tem separadores.
func (w *writer) rule() {
	if w.rules && w.line < w.bottom {
		w.c.Text(w.x, w.line, "├"+strings.Repeat("─", w.width-2)+"┤", Border)
		w.line++
	}
}

func (w *writer) hints(pairs [][2]string) {
	if w.line < w.bottom {
		Hints(w.c, w.left, w.line, w.inner, pairs)
	}
	w.line++
}

func (s *Settings) drawList(w *writer, visible int, g geometry) {
	for i := range visible {
		n := s.offset + i
		style, marker := tcell.StyleDefault, "  "
		if n == s.cursor {
			style, marker = Selected, "▸ "
		}
		if i == 0 && s.offset > 0 {
			w.c.Put(w.x+w.width-1, w.line, "▲", Title)
		}
		if i == visible-1 && s.offset+visible < len(s.Rows) {
			w.c.Put(w.x+w.width-1, w.line, "▼", Title)
		}
		w.put(s.rowText(s.Rows[n], marker, g.inner, g.label, g.bar), style)
	}
}

// drawKeys escreve a navegação (nav linhas) e as teclas de salvar.
func (s *Settings) drawKeys(w *writer, nav int) {
	if nav > 1 {
		w.hints([][2]string{{"↑↓", "escolhe"}, {"←→", "muda"}})
	}
	if nav > 0 {
		w.hints(rowKeys[s.Selected().Kind])
	}
	keys := [][2]string{{"Enter", "salvar"}, {"Esc/q", "cancelar"}}
	if w.inner < 30 {
		keys = [][2]string{{"Enter", "ok"}, {"Esc/q", "sai"}}
	}
	w.hints(keys)
}

// rowKeys são os atalhos próprios de cada controle.
var rowKeys = map[SettingKind][][2]string{
	ToggleKind: {{"<space>/p", "marca"}},
	ChoiceKind: {{"<space>/p", "troca"}},
	RangeKind:  {{"PgUp/Dn", "±10"}, {"Home/End", "limite"}},
}

// rowText é uma linha da lista, preenchida até width.
func (s *Settings) rowText(row SettingRow, marker string, width, label, bar int) string {
	control := s.control(row, bar)
	room := max(width-2-1-utf8.RuneCountInString(control), 0)
	name := row.Label
	if utf8.RuneCountInString(name) > room && row.Short != "" {
		name = row.Short
	}
	name = clipEllipsis(name, room)
	pad := min(label, room) - utf8.RuneCountInString(name)
	text := marker + name + strings.Repeat(" ", max(pad, 0)+1) + control
	return clip(text+strings.Repeat(" ", max(width-utf8.RuneCountInString(text), 0)), width)
}

// control desenha o valor da linha; bar zero é o formato curto.
func (s *Settings) control(row SettingRow, bar int) string {
	switch row.Kind {
	case ToggleKind:
		if on, _ := s.Values[row.Key].(bool); on {
			return "[x]"
		}
		return "[ ]"
	case RangeKind:
		n, _ := s.Values[row.Key].(int)
		if bar == 0 {
			return fmt.Sprintf("‹ %3d ›", n)
		}
		filled := 0
		if n > row.Min && row.Max > row.Min {
			filled = max((n-row.Min)*bar/(row.Max-row.Min), 1)
		}
		filled = min(filled, bar)
		return fmt.Sprintf("◂%s%s %3d ▸", strings.Repeat("━", filled), strings.Repeat("─", bar-filled), n)
	}
	text, _ := s.Values[row.Key].(string)
	return "‹ " + text + " ›"
}
