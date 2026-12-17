package snake

import (
	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/loop"
)

var directions = map[input.Kind]Direction{
	input.Up: Up, input.Down: Down, input.Left: Left, input.Right: Right,
}

// HandleEvent trata um evento do teclado ou do foco; true para sair do jogo.
func (s *Session) HandleEvent(event input.Event) (quit bool) {
	if s.modal == settingsModal {
		// antes do q genérico: no diálogo ele só descarta as mudanças
		switch event.Kind {
		case input.EOF, input.Interrupt, input.FocusIn, input.FocusOut:
		default:
			s.settingsEvent(event)
			return false
		}
	}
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
		if s.modal != quitModal {
			s.openModal(quitModal)
		}
		return false
	case input.FocusIn, input.FocusOut:
		s.isFocused = event.Kind == input.FocusIn
		if s.modal != noModal {
			return false
		}
	}
	if s.modal != noModal {
		return s.modalEvent(event)
	}
	s.boardEvent(event)
	return false
}

// boardEvent trata uma tecla ou um evento de foco sem modal aberto: abrir a
// ajuda, recomeçar, pausar, retomar ou virar a cobrinha.
func (s *Session) boardEvent(event input.Event) {
	if event.Kind == input.Settings {
		s.openSettings()
		return
	}
	if event.Kind == input.Help && s.over == nil && s.fits() {
		s.openModal(helpModal)
		return
	}
	if s.over != nil {
		if event.Kind == input.Restart {
			s.restart()
		}
		return
	}
	if event.Kind == input.FocusIn || event.Kind == input.FocusOut {
		if s.cfg.Bool(config.PauseOnFocusOutKey) {
			s.loop.Handle(event.Kind)
		}
		return
	}
	if s.loop.Handle(event.Kind) {
		// p/espaço com o tabuleiro sem caber: vira pausa Small, que retoma sozinha no resize
		if s.loop.State() == loop.Resuming && !s.fits() {
			s.loop.Pause(loop.Small)
		}
		return
	}
	if direction, ok := directions[event.Kind]; ok && s.game != nil && s.loop.State() != loop.Paused {
		s.game.Turn(direction)
	}
}
