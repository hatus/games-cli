package input

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui/screentest"
)

func runeKey(s string, mod tcell.ModMask) *tcell.EventKey {
	return tcell.NewEventKey(tcell.KeyRune, s, mod)
}

func TestTranslate(t *testing.T) {
	for _, tc := range []struct {
		name string
		ev   tcell.Event
		want Event
	}{
		{"seta", tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone), Event{Kind: Up}},
		{"seta com modificador", tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModCtrl), Event{Kind: Left}},
		{"w", runeKey("w", tcell.ModNone), Event{Kind: Up}},
		{"J", runeKey("J", tcell.ModNone), Event{Kind: Down}},
		{"h", runeKey("h", tcell.ModNone), Event{Kind: Left}},
		{"D", runeKey("D", tcell.ModNone), Event{Kind: Right}},
		{"p", runeKey("p", tcell.ModNone), Event{Kind: PauseToggle}},
		{"espaço", runeKey(" ", tcell.ModNone), Event{Kind: PauseToggle}},
		{"P", runeKey("P", tcell.ModNone), Event{Kind: Pause}},
		{"Q", runeKey("Q", tcell.ModNone), Event{Kind: Quit}},
		{"r", runeKey("r", tcell.ModNone), Event{Kind: Restart}},
		{"?", runeKey("?", tcell.ModNone), Event{Kind: Help}},
		{"alt+p", runeKey("p", tcell.ModAlt), Event{Kind: PauseToggle}},
		{"enter", tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), Event{Kind: Enter}},
		{"nova linha", runeKey("\n", tcell.ModNone), Event{Kind: Enter}},
		{"esc", tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone), Event{Kind: Esc}},
		{"ctrl+c", runeKey("c", tcell.ModCtrl), Event{Kind: Interrupt}},
		{"ctrl+c com outro modificador", runeKey("c", tcell.ModCtrl|tcell.ModShift), Event{Kind: Interrupt}},
		{"dígito", runeKey("7", tcell.ModNone), Event{Kind: Char, Rune: '7'}},
		{"letra sem função", runeKey("x", tcell.ModNone), Event{Kind: Char, Rune: 'x'}},
		{"focus-in", tcell.NewEventFocus(true), Event{Kind: FocusIn}},
		{"focus-out", tcell.NewEventFocus(false), Event{Kind: FocusOut}},
		{"erro de leitura", tcell.NewEventError(errors.New("sem tty")), Event{Kind: EOF}},
		{"canal fechado", nil, Event{Kind: EOF}},
	} {
		if got, ok := Translate(tc.ev); !ok || got != tc.want {
			t.Errorf("%s: %+v (%v), quero %+v", tc.name, got, ok, tc.want)
		}
	}
}

func TestIgnored(t *testing.T) {
	for name, ev := range map[string]tcell.Event{
		"ctrl+q":      runeKey("q", tcell.ModCtrl),
		"acentuada":   runeKey("é", tcell.ModNone),
		"tab":         tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone),
		"backspace":   tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone),
		"tecla solta": tcell.NewEventKeyEx(tcell.KeyRune, "q", tcell.ModNone, false, 0, 1),
		"resize":      tcell.NewEventResize(80, 24),
	} {
		if got, ok := Translate(ev); ok {
			t.Errorf("%s virou %+v", name, got)
		}
	}
}

// os bytes que um terminal manda, passando pelo tcell de verdade
func TestFromTerminalBytes(t *testing.T) {
	term, screen := screentest.New(t, 80, 24)
	screen.EnableFocus()
	if err := term.Drain(); err != nil {
		t.Fatal(err)
	}

	term.SendRaw([]byte("\x1b[A\x1bOB\x1b[1;5C\x1b[D\x1b[I\x1b[O\x03\r\nP q"))
	want := []Kind{Up, Down, Right, Left, FocusIn, FocusOut, Interrupt, Enter, Enter, Pause, PauseToggle, Quit}
	var got []Kind
	deadline := time.After(2 * time.Second)
	for len(got) < len(want) {
		select {
		case ev := <-screen.EventQ():
			if translated, ok := Translate(ev); ok {
				got = append(got, translated.Kind)
			}
		case <-deadline:
			t.Fatalf("só chegaram %v, quero %v", got, want)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("eventos %v, quero %v", got, want)
	}
}

func TestTranslateSettingsKeys(t *testing.T) {
	for _, tc := range []struct {
		event *tcell.EventKey
		want  Kind
	}{
		{tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), Settings},
		{tcell.NewEventKey(tcell.KeyRune, "C", tcell.ModNone), Settings},
		{tcell.NewEventKey(tcell.KeyPgUp, "", tcell.ModNone), PageUp},
		{tcell.NewEventKey(tcell.KeyPgDn, "", tcell.ModNone), PageDown},
		{tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone), Home},
		{tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone), End},
	} {
		if got, ok := Translate(tc.event); !ok || got.Kind != tc.want {
			t.Errorf("%v: %v %v, esperava %v", tc.event.Name(), got.Kind, ok, tc.want)
		}
	}
}

func TestPlacing(t *testing.T) {
	for key, want := range map[string]Event{
		" ": {Kind: Place}, "p": {Kind: PauseToggle}, "P": {Kind: Pause}, "?": {Kind: Help},
		"1": {Kind: Char, Rune: '1'}, "l": {Kind: Right}, "q": {Kind: Quit},
	} {
		if got, ok := Placing(runeKey(key, tcell.ModNone)); !ok || got != want {
			t.Errorf("%q: %+v (%v), quero %+v", key, got, ok, want)
		}
	}
}
