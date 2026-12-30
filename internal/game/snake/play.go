package snake

import (
	"context"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui/canvas"
	"github.com/hatus/go-libs/tui/runloop"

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

// play joga uma partida até a pessoa sair; true se a tela fechou (EOF).
func play(ctx context.Context, screen tcell.Screen, env game.Env) (gone bool) {
	session := newSession(canvas.New(screen), env, deps{
		now: time.Now,
		beep: func() {
			_ = screen.Beep()
		},
	})
	defer session.Close()
	return runloop.Run(ctx, screen, session, input.Translate)
}
