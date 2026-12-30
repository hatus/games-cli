package snake

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hatus/go-libs/tui/screentest"

	"github.com/hatus/games-cli/internal/input"
)

// TestSnapshots guarda a aparência de cada tela para pegar mudança visual sem intenção.
func TestSnapshots(t *testing.T) {
	screentest.Env(t)
	scenes := []struct {
		name string
		play func(*fixture)
	}{
		{"jogo", func(*fixture) {}},
		{"pausa", func(f *fixture) { f.send(input.PauseToggle) }},
		{"ajuda", func(f *fixture) { f.send(input.Help) }},
		{"sair", func(f *fixture) { f.scored(3); f.send(input.Quit) }},
		{"fim", func(f *fixture) { f.scored(5); f.session.finish(Died) }},
		{"vitoria", func(f *fixture) { f.scored(5); f.session.finish(Won) }},
		{"config", func(f *fixture) { f.saving(nil); f.send(input.Settings) }},
		{"config-so-leitura", func(f *fixture) { f.edit("sound", input.PauseToggle) }},
		{"config-erro", func(f *fixture) {
			f.saving(errors.New("disco cheio"))
			f.edit("sound", input.PauseToggle)
		}},
	}
	for _, size := range [][2]int{{80, 24}, {44, 16}, {30, 12}} {
		for _, scene := range scenes {
			name := fmt.Sprintf("%s-%dx%d", scene.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				fixture := newFixture(t, options{cols: size[0], rows: size[1]})
				scene.play(fixture)
				shoot(fixture, size, name)
			})
		}
	}
}

func TestSnapshotCountdown(t *testing.T) {
	screentest.Env(t)
	fixture := newFixture(t, options{})
	fixture.session.cfg["resume_seconds"] = 3
	fixture.send(input.PauseToggle, input.PauseToggle)
	shoot(fixture, [2]int{80, 24}, "contagem-80x24")
}

func TestSnapshotSmallTerminal(t *testing.T) {
	screentest.Env(t)
	fixture := newFixture(t, options{cols: 16, rows: 8})
	shoot(fixture, [2]int{16, 8}, "pequeno-16x8")
}

func shoot(f *fixture, size [2]int, name string) {
	f.t.Helper()
	for i := range f.session.top {
		f.session.top[i].Date = "15/01/26 16:20" // o banco usa a hora real
	}
	f.session.Draw()
	f.screen.Show()
	screentest.Assert(f.t, f.term, size[0], size[1], name)
}
