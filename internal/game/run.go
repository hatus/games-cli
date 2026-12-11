package game

import (
	"context"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/input"
)

// Session é o que o laço precisa de um jogo em andamento.
type Session interface {
	Draw()
	Update()
	// Timeout é quanto falta para o Update ter o que fazer.
	Timeout() time.Duration
	Resize()
	HandleEvent(input.Event) (quit bool)
}

// Run roda o laço do jogo numa só goroutine: desenha, espera um evento, o prazo
// do relógio ou o cancelamento, trata tudo o que já chegou, anda o relógio e
// desenha de novo. translate diz que evento do jogo é o do tcell. Devolve true se
// a tela fechou (EOF).
func Run(ctx context.Context, screen tcell.Screen, s Session, translate func(tcell.Event) (input.Event, bool)) (gone bool) {
	draw := func() {
		s.Draw()
		screen.Show()
	}
	// handle passa um evento à sessão; quit para sair, e closed se foi porque a
	// tela fechou.
	handle := func(ev tcell.Event) (quit, closed bool) {
		if _, ok := ev.(*tcell.EventResize); ok {
			screen.Sync()
			s.Resize()
			return false, false
		}
		translated, ok := translate(ev)
		if !ok {
			return false, false
		}
		return s.HandleEvent(translated), translated.Kind == input.EOF
	}
	draw()
	timer := time.NewTimer(s.Timeout())
	defer timer.Stop()
	events := screen.EventQ()
	for {
		select {
		case <-ctx.Done():
			return false
		case ev := <-events:
			if quit, closed := handle(ev); quit {
				return closed
			}
			for pending := true; pending; {
				select {
				case ev := <-events:
					if quit, closed := handle(ev); quit {
						return closed
					}
				default:
					pending = false
				}
			}
		case <-timer.C:
		}
		s.Update()
		draw()
		timer.Reset(s.Timeout())
	}
}
