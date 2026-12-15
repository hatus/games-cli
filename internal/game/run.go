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
func Run(ctx context.Context, screen tcell.Screen, session Session, translate func(tcell.Event) (input.Event, bool)) (gone bool) {
	run := runner{screen: screen, session: session, translate: translate}
	run.draw()
	timer := time.NewTimer(session.Timeout())
	defer timer.Stop()
	events := screen.EventQ()
	for {
		select {
		case <-ctx.Done():
			return false
		case event := <-events:
			if quit, closed := run.handleQueued(event, events); quit {
				return closed
			}
		case <-timer.C:
		}
		session.Update()
		run.draw()
		timer.Reset(session.Timeout())
	}
}

// runner junta o que o laço precisa para desenhar e tratar eventos.
type runner struct {
	screen    tcell.Screen
	session   Session
	translate func(tcell.Event) (input.Event, bool)
}

func (r runner) draw() {
	r.session.Draw()
	r.screen.Show()
}

// handle passa um evento à sessão; quit para sair, e closed se foi porque a tela
// fechou.
func (r runner) handle(event tcell.Event) (quit, closed bool) {
	if _, ok := event.(*tcell.EventResize); ok {
		r.screen.Sync()
		r.session.Resize()
		return false, false
	}
	translated, ok := r.translate(event)
	if !ok {
		return false, false
	}
	return r.session.HandleEvent(translated), translated.Kind == input.EOF
}

// handleQueued trata first e tudo o que já chegou depois dele, até um pedir para
// sair.
func (r runner) handleQueued(first tcell.Event, events <-chan tcell.Event) (quit, closed bool) {
	for event := first; ; {
		if quit, closed := r.handle(event); quit {
			return true, closed
		}
		select {
		case event = <-events:
		default:
			return false, false
		}
	}
}
