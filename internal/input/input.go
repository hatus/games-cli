// Package input traduz os eventos do tcell nos eventos dos jogos. A leitura do
// tty e o reconhecimento das sequências de escape ficam com o tcell.
package input

import "github.com/gdamore/tcell/v3"

// Kind é o que o jogador fez.
type Kind int

// Eventos dos jogos.
const (
	Up Kind = iota + 1
	Down
	Left
	Right
	PauseToggle // p ou espaço
	Pause       // P: só pausa
	Quit        // q
	Interrupt   // Ctrl+C
	Restart     // r
	Enter
	Esc
	Help // ?
	FocusIn
	FocusOut
	Char     // outro caractere imprimível, em Event.Rune
	EOF      // o terminal sumiu
	Settings // c: configurações
	PageUp
	PageDown
	Home
	End

	// só no Typing, para quem digita texto
	Backspace
	Tab
	DeleteWord // Ctrl+W
	PasteStart // o que vier até o PasteEnd foi colado
	PasteEnd
	Records // Ctrl+R: recordes
)

// Event é um evento do jogo.
type Event struct {
	Kind Kind
	Rune rune // só em Char
}

var keys = map[tcell.Key]Kind{
	tcell.KeyPgUp:  PageUp,
	tcell.KeyPgDn:  PageDown,
	tcell.KeyHome:  Home,
	tcell.KeyEnd:   End,
	tcell.KeyUp:    Up,
	tcell.KeyDown:  Down,
	tcell.KeyLeft:  Left,
	tcell.KeyRight: Right,
	tcell.KeyEnter: Enter,
	tcell.KeyCtrlJ: Enter, // é como o \n chega
	tcell.KeyEsc:   Esc,
	tcell.KeyCtrlC: Interrupt,
}

var runes = map[rune]Kind{
	'w': Up, 'W': Up, 'k': Up, 'K': Up,
	's': Down, 'S': Down, 'j': Down, 'J': Down,
	'a': Left, 'A': Left, 'h': Left, 'H': Left,
	'd': Right, 'D': Right, 'l': Right, 'L': Right,
	'p': PauseToggle, ' ': PauseToggle, 'P': Pause,
	'q': Quit, 'Q': Quit,
	'r': Restart, 'R': Restart,
	'?': Help,
	'c': Settings, 'C': Settings,
}

// Translate diz que evento do jogo é event; falso quando o jogo o ignora. Um event
// nil é o canal de eventos fechado.
func Translate(event tcell.Event) (Event, bool) {
	switch typed := event.(type) {
	case nil, *tcell.EventError:
		return Event{Kind: EOF}, true
	case *tcell.EventFocus:
		if typed.Focused {
			return Event{Kind: FocusIn}, true
		}
		return Event{Kind: FocusOut}, true
	case *tcell.EventKey:
		return key(typed)
	}
	return Event{}, false
}

func key(event *tcell.EventKey) (Event, bool) {
	if !event.Pressed() {
		return Event{}, false
	}
	if event.Key() != tcell.KeyRune {
		kind, ok := keys[event.Key()]
		return Event{Kind: kind}, ok
	}
	text := []rune(event.Str())
	if len(text) != 1 {
		return Event{}, false
	}
	char := text[0]
	// o Ctrl+C também chega como letra quando há outro modificador junto
	if event.Modifiers()&tcell.ModCtrl != 0 {
		if char == 'c' || char == 'C' {
			return Event{Kind: Interrupt}, true
		}
		return Event{}, false
	}
	if kind, ok := runes[char]; ok {
		return Event{Kind: kind}, true
	}
	if char > ' ' && char <= '~' {
		return Event{Kind: Char, Rune: char}, true
	}
	return Event{}, false
}
