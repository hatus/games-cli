package snake

import (
	"context"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/screentest"
)

// startPlay roda play numa goroutine, com a config padrão, e devolve um canal
// que fecha quando ele volta.
func startPlay(ctx context.Context, t *testing.T, screen tcell.Screen) <-chan struct{} {
	t.Helper()
	cfg, _ := config.Load("", gameName, Schema())
	cfg["sound"] = false
	done := make(chan struct{})
	go func() {
		defer close(done)
		play(ctx, screen, game.Env{Config: cfg})
	}()
	return done
}

func waitFor(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("play não voltou: %s", what)
	}
}

func TestPlayReturnsWhenPlayerConfirmsQuit(t *testing.T) {
	term, screen := screentest.New(t, 80, 24)
	done := startPlay(context.Background(), t, screen)
	term.SendRaw([]byte("q"))
	select {
	case <-done:
		t.Fatal("q sozinho não deveria sair: pede confirmação")
	case <-time.After(100 * time.Millisecond):
	}
	term.SendRaw([]byte("\r"))
	waitFor(t, done, "Enter confirma a saída")
}

func TestPlayReturnsOnCancel(t *testing.T) {
	_, screen := screentest.New(t, 80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	done := startPlay(ctx, t, screen)
	cancel()
	waitFor(t, done, "o contexto foi cancelado")
}

func TestPlayReportsTheTerminalIsGone(t *testing.T) {
	term, screen := screentest.New(t, 80, 24)
	cfg, _ := config.Load("", gameName, Schema())
	cfg["sound"] = false
	gone := make(chan bool, 1)
	go func() { gone <- play(context.Background(), screen, game.Env{Config: cfg}) }()
	_ = term.Stop() // a leitura do tty falha: o tcell entrega um EventError
	select {
	case got := <-gone:
		if !got {
			t.Error("play voltou sem dizer que a tela fechou")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("play não voltou com a tela fechada")
	}
}

func TestPlayHandlesResizeAndKeys(t *testing.T) {
	term, screen := screentest.New(t, 80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startPlay(ctx, t, screen)
	term.SetSize(vt.Coord{X: 40, Y: 20})
	term.SendRaw([]byte("p"))
	term.SendRaw([]byte("q"))
	term.SendRaw([]byte("\r"))
	waitFor(t, done, "depois de resize e teclas")
}
