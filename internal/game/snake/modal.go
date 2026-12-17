package snake

import (
	"maps"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/loop"
	"github.com/hatus/games-cli/internal/ui"
)

// modal é a caixa aberta por cima da partida.
type modal int

const (
	noModal modal = iota
	helpModal
	quitModal
	settingsModal
)

// openModal pausa a partida; trocar de modal preserva a pausa que havia antes.
func (s *Session) openModal(next modal) {
	if s.modal == noModal {
		s.modalPause = loop.NoReason
		if s.loop.State() == loop.Paused {
			s.modalPause = s.loop.Reason()
		}
		if s.modalPause == loop.Focus {
			s.isFocused = false
		}
		s.loop.Pause(loop.User)
	}
	s.modal = next
}

func (s *Session) closeModal() {
	s.modal = noModal
	s.dialog = nil
	s.loop.Resume(loop.AnyReason)
	switch {
	case s.modalPause == loop.User:
		s.loop.Pause(loop.User)
	case !s.fits():
		s.loop.Pause(loop.Small)
	case !s.isFocused && s.cfg.Bool(config.PauseOnFocusOutKey):
		s.loop.Pause(loop.Focus)
	}
	// o terminal pode ter crescido com o diálogo aberto, e ainda não há tabuleiro
	if s.game == nil {
		s.checkSize()
	}
}

// openSettings abre o diálogo com a config que a próxima partida vai usar.
func (s *Session) openSettings() {
	if !ui.SettingsFits(s.canvas) {
		return
	}
	width, height := MinWidth, MinHeight
	if s.game != nil {
		width, height = s.game.width, s.game.height
	}
	s.dialog = newSettingsDialog(s.next, width, height)
	if s.save == nil {
		s.dialog.Error = readOnly
	}
	s.openModal(settingsModal)
}

// settingsEvent trata uma tecla com o diálogo de configurações aberto.
func (s *Session) settingsEvent(event input.Event) {
	// escondido (terminal pequeno demais), só dá para fechar
	if !ui.SettingsFits(s.canvas) && event.Kind != input.Esc && event.Kind != input.Quit {
		return
	}
	switch s.dialog.Key(event) {
	case ui.SettingsCancel:
		s.closeModal()
	case ui.SettingsSave:
		s.saveSettings()
	}
}

// saveSettings grava o que mudou. O som vale na hora; o resto, na próxima partida.
// Se a gravação falha, o diálogo continua aberto.
func (s *Session) saveSettings() {
	changes := s.dialog.changes()
	if len(changes) == 0 {
		s.closeModal()
		return
	}
	if s.save == nil {
		s.dialog.Error = readOnly
		return
	}
	if err := s.save(changes); err != nil {
		s.dialog.Error = "Não salvou: " + config.SaveReason(err) + "."
		s.warn(err.Error())
		return
	}
	next := maps.Clone(s.next)
	maps.Copy(next, changes)
	s.next = next
	if soundOn, ok := changes[soundKey].(bool); ok {
		s.sound.SetEnabled(soundOn)
	}
	// partida que nem começou e não cabe na tela: refaz já, senão um tabuleiro
	// grande demais deixaria a pessoa presa no aviso de terminal pequeno
	if s.over == nil && s.played == 0 && !s.fits() && !s.newGame() {
		s.game = nil
	}
	s.closeModal()
}

// modalEvent trata uma tecla com um modal aberto; true para sair.
func (s *Session) modalEvent(event input.Event) (quit bool) {
	if s.modal == helpModal {
		if event.Kind == input.Help || event.Kind == input.Esc {
			s.closeModal()
		}
		return false
	}
	if event.Kind == input.Enter && s.fits() {
		s.leave()
		return true
	}
	if event.Kind == input.Esc || event.Kind == input.PauseToggle {
		s.closeModal()
	}
	return false
}
