package input

import (
	"unicode"

	"github.com/gdamore/tcell/v3"
)

var typingKeys = map[tcell.Key]Kind{
	tcell.KeyBackspace: Backspace, // o tcell já trata o Backspace2 como este
	tcell.KeyTab:       Tab,
	tcell.KeyCtrlW:     DeleteWord,
	tcell.KeyCtrlR:     Records,
	tcell.KeyUp:        Up,
	tcell.KeyDown:      Down,
	tcell.KeyLeft:      Left,
	tcell.KeyRight:     Right,
	tcell.KeyEnter:     Enter,
	tcell.KeyCtrlJ:     Enter,
	tcell.KeyEsc:       Esc,
	tcell.KeyCtrlC:     Interrupt,
}

// Typing é o Translate de quem digita texto: todo caractere imprimível, inclusive
// o espaço e os acentuados, vem como Char; não há atalho de letra. Um caractere
// que o terminal manda em mais de uma runa (letra e acento combinante) é
// ignorado.
func Typing(event tcell.Event) (Event, bool) {
	switch typed := event.(type) {
	case *tcell.EventPaste:
		if typed.Start() {
			return Event{Kind: PasteStart}, true
		}
		return Event{Kind: PasteEnd}, true
	case *tcell.EventKey:
		return typingKey(typed)
	}
	return Translate(event) // foco e fim da tela
}

func typingKey(event *tcell.EventKey) (Event, bool) {
	if !event.Pressed() {
		return Event{}, false
	}
	if event.Key() != tcell.KeyRune {
		kind, ok := typingKeys[event.Key()]
		return Event{Kind: kind}, ok
	}
	text := []rune(event.Str())
	if len(text) != 1 || !unicode.IsPrint(text[0]) {
		return Event{}, false
	}
	// com modificador a letra é atalho, não texto
	if event.Modifiers()&tcell.ModCtrl != 0 {
		switch unicode.ToLower(text[0]) {
		case 'c':
			return Event{Kind: Interrupt}, true
		case 'w':
			return Event{Kind: DeleteWord}, true
		case 'r':
			return Event{Kind: Records}, true
		}
		return Event{}, false
	}
	if event.Modifiers()&tcell.ModAlt != 0 {
		return Event{}, false
	}
	return Event{Kind: Char, Rune: text[0]}, true
}
