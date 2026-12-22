package blocks

import (
	"maps"
	"time"

	"github.com/hatus/games-cli/internal/sound"
	"github.com/hatus/games-cli/internal/ui"
)

// loadBest lê o recorde; se a leitura falha, avisa e deixa o recorde incerto.
func (s *Session) loadBest() {
	var err error
	s.best, _, err = s.store.Best(gameName)
	s.isBestUnknown = err != nil
	if err != nil {
		s.warn(err.Error())
	}
}

// record grava a partida; extra entra no meta. False se a gravação falhou.
func (s *Session) record(extra map[string]any) bool {
	s.updateClock()
	meta := map[string]any{
		"scoring": scoringFormat, "lines": s.game.Lines(), "pieces": s.game.Pieces(),
	}
	maps.Copy(meta, extra)
	seconds := int(s.played.Round(time.Second) / time.Second)
	if _, err := s.store.Record(gameName, s.game.Score(), seconds, meta); err != nil {
		s.warn(err.Error())
		return false
	}
	return true
}

// finish encerra a partida, guarda o resultado para a tela e toca o som do fim.
func (s *Session) finish() {
	over := ui.Result{Score: s.game.Score()}
	if s.store != nil {
		// relê antes de gravar: outro terminal pode ter batido o recorde nesse meio-tempo
		best, _, err := s.store.Best(gameName)
		s.isBestUnknown = err != nil
		if err == nil {
			s.best = best
		}
		isRecorded := s.record(nil)
		if isRecorded && err != nil { // se a gravação também falhou, ela já avisou
			s.warn(err.Error())
		}
		over.NewBest = isRecorded && !s.isBestUnknown && over.Score > s.best
	}
	s.over = &over
	if over.NewBest {
		s.sound.Play(sound.Record)
		return
	}
	s.sound.Play(sound.Died)
}

// leave sai da partida; os pontos já feitos ficam gravados como abandonados.
func (s *Session) leave() {
	if s.store != nil && s.over == nil && s.game.Score() > 0 {
		s.record(map[string]any{"abandoned": 1})
	}
}
