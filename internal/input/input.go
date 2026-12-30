// Package input são os eventos dos jogos: os do go-libs/tui/input, mais a pausa por P, a
// ajuda por ? e os de quem digita texto.
package input

import (
	"github.com/gdamore/tcell/v3"
	lib "github.com/hatus/go-libs/tui/input"
)

// Kind é o que o jogador fez.
type Kind = lib.Kind

// Event é um evento do jogo.
type Event = lib.Event

// Eventos que o go-libs já traduz.
const (
	Up          = lib.Up
	Down        = lib.Down
	Left        = lib.Left
	Right       = lib.Right
	PauseToggle = lib.PauseToggle
	Quit        = lib.Quit
	Interrupt   = lib.Interrupt
	Restart     = lib.Restart
	Enter       = lib.Enter
	Esc         = lib.Esc
	FocusIn     = lib.FocusIn
	FocusOut    = lib.FocusOut
	Char        = lib.Char
	EOF         = lib.EOF
	Settings    = lib.Settings
	PageUp      = lib.PageUp
	PageDown    = lib.PageDown
	Home        = lib.Home
	End         = lib.End
)

// Eventos só dos jogos.
const (
	Pause Kind = lib.Custom + iota // P: só pausa
	Help                           // ?

	// só no Typing, para quem digita texto
	Backspace
	Tab
	DeleteWord // Ctrl+W
	PasteStart // o que vier até o PasteEnd foi colado
	PasteEnd
	Records // Ctrl+R: recordes

	Place // espaço, só no Placing: solta a peça
)

var (
	runes        = gameRunes()
	placingRunes = pieceRunes()
)

func gameRunes() map[rune]Kind {
	keys := lib.DefaultRunes()
	keys['P'] = Pause
	keys['?'] = Help
	return keys
}

func pieceRunes() map[rune]Kind {
	keys := gameRunes()
	keys[' '] = Place
	return keys
}

// Translate diz que evento do jogo é event; falso quando o jogo o ignora. Um event
// nil é o canal de eventos fechado.
func Translate(event tcell.Event) (Event, bool) {
	return lib.TranslateWith(event, runes)
}

// Placing é o Translate de quem posiciona peças: o espaço vem como Place, e não
// como a pausa, para o p não soltar uma peça.
func Placing(event tcell.Event) (Event, bool) {
	return lib.TranslateWith(event, placingRunes)
}
