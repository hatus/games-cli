package typer

import (
	"fmt"
	"testing"
	"time"

	"github.com/hatus/go-libs/tui/screentest"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/input"
)

// TestSnapshots guarda a aparência de cada tela para pegar mudança visual sem intenção.
func TestSnapshots(t *testing.T) {
	screentest.Env(t)
	for _, size := range [][2]int{{80, 24}, {40, 12}, {30, 10}, {29, 9}} {
		name := fmt.Sprintf("%dx%d", size[0], size[1])
		t.Run(name, func(t *testing.T) {
			fixture := newFixture(t, size[0], size[1], func(cfg config.Values) { cfg["mode"] = modeWords })
			shoot(fixture, size, "inicio-"+name)
			fixture.answer(12)
			shoot(fixture, size, "digitando-"+name)
			fixture.now = fixture.now.Add(time.Minute)
			fixture.answer(13)
			shoot(fixture, size, "resultado-"+name)
		})
	}
}

func TestSnapshotRecords(t *testing.T) {
	screentest.Env(t)
	for _, size := range [][2]int{{80, 24}, {30, 10}} {
		name := fmt.Sprintf("recordes-%dx%d", size[0], size[1])
		t.Run(name, func(t *testing.T) {
			fixture := newFixture(t, size[0], size[1])
			fixture.record(40)
			fixture.record(55)
			fixture.send(input.Records)
			for i := range fixture.session.history.top {
				fixture.session.history.top[i].PlayedAt = "15/01/2026 16:20" // o banco usa a hora real
			}
			shoot(fixture, size, name)
		})
	}
}

func shoot(f *fixture, size [2]int, name string) {
	f.t.Helper()
	f.session.Draw()
	f.tty.Show()
	screentest.Assert(f.t, f.term, size[0], size[1], name)
}
