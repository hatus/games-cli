package snake

import (
	"context"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/input"
)

// Definition é a cobrinha, para o registro do `games`.
func Definition() game.Game {
	return game.Game{
		Name:        gameName,
		Description: "cobrinha clássica: come frutas e a cauda cresce",
		Schema:      Schema(),
		Size:        size,
		Play:        play,
	}
}

// play roda o laço do jogo numa só goroutine: desenha, espera um evento, o prazo
// do relógio ou o cancelamento, trata tudo o que já chegou, anda o relógio e
// desenha de novo. Devolve true se a tela fechou (EOF).
func play(ctx context.Context, screen tcell.Screen, env game.Env) (gone bool) {
	s := newSession(canvas.New(screen), env, deps{
		now: time.Now,
		beep: func() {
			_ = screen.Beep()
		},
	})
	defer s.Close()
	draw := func() {
		s.Draw()
		screen.Show()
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
			if quit, closed := handle(screen, s, ev); quit {
				return closed
			}
			for pending := true; pending; {
				select {
				case ev := <-events:
					if quit, closed := handle(screen, s, ev); quit {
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

// handle passa um evento do tcell à partida; quit para sair, e gone se foi porque
// a tela fechou.
func handle(screen tcell.Screen, s *Session, ev tcell.Event) (quit, gone bool) {
	if _, ok := ev.(*tcell.EventResize); ok {
		screen.Sync()
		s.Resize()
		return false, false
	}
	translated, ok := input.Translate(ev)
	if !ok {
		return false, false
	}
	return s.HandleEvent(translated), translated.Kind == input.EOF
}
