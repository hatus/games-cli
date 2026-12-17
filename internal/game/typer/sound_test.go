package typer

import (
	"testing"
	"time"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/sound"
	"github.com/hatus/games-cli/internal/ui"
)

func TestEndEffect(t *testing.T) {
	check(t, endEffect(ui.TypingResult{}), sound.Finished, "fim sem recorde")
	check(t, endEffect(ui.TypingResult{NewBest: true}), sound.Record, "fim com recorde")
}

// Sem diretório de sons (SoundDir vazio), o fim do teste toca o sino.
func TestEndOfTestPlaysSound(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		bells   int
	}{
		{"ligado", true, 1},
		{"desligado", false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newFixture(t, 80, 24, func(cfg config.Values) { cfg[soundKey] = tc.enabled })
			fixture.write("a")
			fixture.now = fixture.now.Add(time.Minute)
			fixture.session.Update()
			check(t, fixture.session.state, done, "estado depois do prazo")
			check(t, fixture.bells, tc.bells, "sinos")
		})
	}
}
