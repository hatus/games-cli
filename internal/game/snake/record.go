package snake

import (
	"regexp"
	"time"

	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/ui"
)

// shortYear tira o século do ano: "15/01/2026 16:20" vira "15/01/26 16:20".
var shortYear = regexp.MustCompile(`^(\d\d/\d\d/)\d\d(\d\d \d\d:\d\d)$`)

// loadTop lê o ranking; nil se não há banco ou se a leitura falha.
func (s *Session) loadTop() []Top {
	if s.store == nil {
		return nil
	}
	entries, err := s.store.Top(gameName, topRows)
	if err != nil {
		s.warn(err.Error())
		return nil
	}
	top := make([]Top, len(entries))
	for i, entry := range entries {
		top[i] = Top{Score: entry.Score, Date: shortYear.ReplaceAllString(score.LocalTime(entry.PlayedAt), "${1}${2}")}
	}
	return top
}

// record grava a partida; extra entra no meta. False se a gravação falhou.
func (s *Session) record(extra map[string]any) bool {
	wrap := 0
	if s.cfg.Bool(wrapWallsKey) {
		wrap = 1
	}
	meta := map[string]any{
		"scoring": scoringFormat, "level": s.game.Level(), "fruits": s.game.Fruits(),
		"width": s.game.Width(), "height": s.game.Height(), "wrap": wrap,
	}
	for key, value := range extra {
		meta[key] = value
	}
	seconds := int((s.played + time.Second/2) / time.Second)
	if _, err := s.store.Record(gameName, s.game.Score(), seconds, meta); err != nil {
		s.warn(err.Error())
		return false
	}
	return true
}

// finish encerra a partida e guarda o resultado para a tela de fim de jogo.
func (s *Session) finish(result Result) {
	over := ui.Result{Score: s.game.Score(), Won: result == Won, Config: true}
	if s.store != nil {
		recorded := s.record(nil)
		beatsBest := !s.hasBest || over.Score > s.best
		over.NewBest = recorded && over.Score > 0 && beatsBest && !s.isBestUnknown
		s.top = s.loadTop()
	}
	s.over = &over
}

// leave sai da partida; os pontos já feitos ficam gravados como abandonados.
func (s *Session) leave() {
	if s.store != nil && s.game != nil && s.over == nil && s.game.Score() > 0 {
		s.record(map[string]any{"abandoned": 1})
	}
}
