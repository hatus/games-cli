package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/hatus/games-cli/internal/snapshot"
)

func TestSnapshotMenu(t *testing.T) {
	snapshot.Env(t)
	for _, size := range [][2]int{{80, 24}, {30, 10}, {16, 6}} {
		name := fmt.Sprintf("menu-%dx%d", size[0], size[1])
		t.Run(name, func(t *testing.T) {
			testRig := newRig(t)
			testRig.withTerminal()
			terms := make(chan vt.MockTerm, 1)
			testRig.app.openScreen = sizedScreen(size, terms)
			done := make(chan result)
			go func() { done <- testRig.run() }()
			term := <-terms
			waitForStableScreen(term, size)
			snapshot.Assert(t, term, size[0], size[1], name)
			term.KeyTap(vt.KeyEsc)
			expect(t, <-done, 0)
		})
	}
}

func sizedScreen(size [2]int, terms chan<- vt.MockTerm) func() (tcell.Screen, error) {
	return func() (tcell.Screen, error) {
		term := vt.NewMockTerm(vt.MockOptSize{X: vt.Col(size[0]), Y: vt.Row(size[1])})
		screen, err := tcell.NewTerminfoScreenFromTty(term, screenOptions...)
		if err != nil {
			return nil, err
		}
		if err := start(screen); err != nil {
			return nil, err
		}
		terms <- term
		return screen, nil
	}
}

// waitForStableScreen espera aparecer texto e o quadro parar de mudar: antes do
// menu a tela já está limpa, e num runner lento ela fica parada assim.
func waitForStableScreen(term vt.MockTerm, size [2]int) {
	last := ""
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		now := snapshot.Take(term, size[0], size[1])
		text, _, _ := strings.Cut(now, "--- estilos")
		hasText := strings.TrimSpace(text) != ""
		if now == last && hasText {
			return
		}
		last = now
	}
}
