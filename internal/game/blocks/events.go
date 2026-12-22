package blocks

import "github.com/hatus/games-cli/internal/input"

var steps = map[input.Kind]Point{
	input.Up: {Y: -1}, input.Down: {Y: 1}, input.Left: {X: -1}, input.Right: {X: 1},
}

// HandleEvent trata um evento do teclado ou do foco; true para sair do jogo.
func (s *Session) HandleEvent(event input.Event) (quit bool) {
	defer s.updateClock()
	switch event.Kind {
	case input.EOF:
		return true // o terminal sumiu: não há o que gravar
	case input.Interrupt:
		s.leave()
		return true
	case input.Quit:
		// sem partida à vista (fim de jogo, terminal pequeno) não há o que confirmar
		if s.over != nil || !s.fits() {
			s.leave()
			return true
		}
		s.modal = quitModal
		return false
	case input.FocusIn, input.FocusOut:
		s.isFocused = event.Kind == input.FocusIn
		return false
	}
	if s.modal != noModal {
		return s.modalEvent(event)
	}
	if s.over != nil {
		if event.Kind == input.Restart {
			s.newGame()
		}
		return false
	}
	if s.fits() {
		s.boardEvent(event)
	}
	return false
}

// boardEvent trata uma tecla com o tabuleiro à vista.
func (s *Session) boardEvent(event input.Event) {
	switch event.Kind {
	case input.Help:
		s.modal = helpModal
	case input.Enter, input.Place:
		s.drop()
	case input.Char:
		s.selectPiece(int(event.Rune - '1'))
	default:
		if step, ok := steps[event.Kind]; ok {
			s.move(step)
		}
	}
}

// modalEvent trata uma tecla com um modal aberto; true para sair.
func (s *Session) modalEvent(event input.Event) (quit bool) {
	if s.modal == helpModal {
		if event.Kind == input.Help || event.Kind == input.Esc {
			s.modal = noModal
		}
		return false
	}
	switch event.Kind {
	case input.Enter:
		if s.fits() {
			s.leave()
			return true
		}
	case input.Esc, input.PauseToggle, input.Place: // o espaço é "Voltar" na caixa
		s.modal = noModal
	}
	return false
}
