// Package input são os eventos dos jogos: os do cli-kit, mais a pausa por P, a
// ajuda por ? e os de quem digita texto.
package input

import (
	"github.com/gdamore/tcell/v3"
	kit "github.com/hatus/cli-kit/input"
)

// Kind é o que o jogador fez.
type Kind = kit.Kind

// Event é um evento do jogo.
type Event = kit.Event

// Eventos que o cli-kit já traduz.
const (
	Up          = kit.Up
	Down        = kit.Down
	Left        = kit.Left
	Right       = kit.Right
	PauseToggle = kit.PauseToggle
	Quit        = kit.Quit
	Interrupt   = kit.Interrupt
	Restart     = kit.Restart
	Enter       = kit.Enter
	Esc         = kit.Esc
	FocusIn     = kit.FocusIn
	FocusOut    = kit.FocusOut
	Char        = kit.Char
	EOF         = kit.EOF
	Settings    = kit.Settings
	PageUp      = kit.PageUp
	PageDown    = kit.PageDown
	Home        = kit.Home
	End         = kit.End
)

// Eventos só dos jogos.
const (
	Pause Kind = kit.Custom + iota // P: só pausa
	Help                           // ?

	// só no Typing, para quem digita texto
	Backspace
	Tab
	DeleteWord // Ctrl+W
	PasteStart // o que vier até o PasteEnd foi colado
	PasteEnd
	Records // Ctrl+R: recordes
)

var runes = gameRunes()

func gameRunes() map[rune]Kind {
	keys := kit.DefaultRunes()
	keys['P'] = Pause
	keys['?'] = Help
	return keys
}

// Translate diz que evento do jogo é event; falso quando o jogo o ignora. Um event
// nil é o canal de eventos fechado.
func Translate(event tcell.Event) (Event, bool) {
	return kit.TranslateWith(event, runes)
}
