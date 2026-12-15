package input

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestTyping(t *testing.T) {
	key := func(k tcell.Key, str string, mod tcell.ModMask) tcell.Event { return tcell.NewEventKey(k, str, mod) }
	char := func(str string) tcell.Event { return key(tcell.KeyRune, str, tcell.ModNone) }
	typed := func(letter rune) Event { return Event{Kind: Char, Rune: letter} }
	for _, tc := range []struct {
		name string
		in   tcell.Event
		want Event
		ok   bool
	}{
		{"letra de atalho", char("q"), typed('q'), true},
		{"p", char("p"), typed('p'), true},
		{"c", char("c"), typed('c'), true},
		{"espaço", char(" "), typed(' '), true},
		{"cedilha", char("ç"), typed('ç'), true},
		{"til", char("ã"), typed('ã'), true},
		{"duas runas", char("ã"), Event{}, false},
		{"backspace", key(tcell.KeyBackspace, "", tcell.ModNone), Event{Kind: Backspace}, true},
		{"backspace2", key(tcell.KeyBackspace2, "", tcell.ModNone), Event{Kind: Backspace}, true},
		{"del como runa", key(tcell.KeyRune, "\x7f", tcell.ModNone), Event{Kind: Backspace}, true},
		{"tab", key(tcell.KeyTab, "", tcell.ModNone), Event{Kind: Tab}, true},
		{"ctrl+w", key(tcell.KeyCtrlW, "", tcell.ModCtrl), Event{Kind: DeleteWord}, true},
		{"ctrl+w como letra", key(tcell.KeyRune, "w", tcell.ModCtrl|tcell.ModShift), Event{Kind: DeleteWord}, true},
		{"ctrl+r", key(tcell.KeyCtrlR, "", tcell.ModCtrl), Event{Kind: Records}, true},
		{"ctrl+r como letra", key(tcell.KeyRune, "r", tcell.ModCtrl), Event{Kind: Records}, true},
		{"ctrl+c", key(tcell.KeyCtrlC, "", tcell.ModCtrl), Event{Kind: Interrupt}, true},
		{"alt+letra", key(tcell.KeyRune, "a", tcell.ModAlt), Event{}, false},
		{"colar início", tcell.NewEventPaste(true), Event{Kind: PasteStart}, true},
		{"colar fim", tcell.NewEventPaste(false), Event{Kind: PasteEnd}, true},
		{"foco", tcell.NewEventFocus(false), Event{Kind: FocusOut}, true},
		{"tela fechada", nil, Event{Kind: EOF}, true},
	} {
		if got, ok := Typing(tc.in); got != tc.want || ok != tc.ok {
			t.Errorf("%s: %+v %v, esperava %+v %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
