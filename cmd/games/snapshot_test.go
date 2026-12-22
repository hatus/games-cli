package main

import (
	"fmt"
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
		screen, err := tcell.NewTerminfoScreenFromTty(term)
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

// waitForStableScreen espera o quadro aparecer e parar de mudar.
func waitForStableScreen(term vt.MockTerm, size [2]int) {
	blank := snapshot.Take(vt.NewMockTerm(vt.MockOptSize{X: vt.Col(size[0]), Y: vt.Row(size[1])}), size[0], size[1])
	last := ""
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		now := snapshot.Take(term, size[0], size[1])
		if now == last && now != blank {
			return
		}
		last = now
	}
}
