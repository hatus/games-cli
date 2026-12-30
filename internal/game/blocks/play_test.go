package blocks

import (
	"context"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui/screentest"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
)

// startPlay roda play numa goroutine; o canal recebe o que ele devolveu.
func startPlay(ctx context.Context, screen tcell.Screen) <-chan bool {
	cfg, _ := config.Load("", gameName, Schema())
	cfg[soundKey] = false
	gone := make(chan bool, 1)
	go func() { gone <- play(ctx, screen, game.Env{Config: cfg}) }()
	return gone
}

func expectGone(t *testing.T, gone <-chan bool, want bool) {
	t.Helper()
	select {
	case got := <-gone:
		if got != want {
			t.Errorf("tela fechada: %v, quero %v", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("play não voltou")
	}
}

func TestPlayQuits(t *testing.T) {
	term, screen := screentest.New(t, 80, 24)
	gone := startPlay(t.Context(), screen)
	term.SendRaw([]byte("q ")) // o espaço volta ao jogo
	select {
	case <-gone:
		t.Fatal("o espaço não confirma a saída")
	case <-time.After(100 * time.Millisecond):
	}
	term.SendRaw([]byte("q\r"))
	expectGone(t, gone, false)
}

func TestPlayReturnsOnCancel(t *testing.T) {
	_, screen := screentest.New(t, 80, 24)
	ctx, cancel := context.WithCancel(t.Context())
	gone := startPlay(ctx, screen)
	cancel()
	expectGone(t, gone, false)
}

func TestPlayReportsTheTerminalIsGone(t *testing.T) {
	term, screen := screentest.New(t, 80, 24)
	gone := startPlay(t.Context(), screen)
	_ = term.Stop()
	expectGone(t, gone, true)
}
