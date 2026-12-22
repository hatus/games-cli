// Package sound são os sons dos jogos; quem toca é o cli-kit/sound.
package sound

import (
	"time"

	kit "github.com/hatus/cli-kit/sound"
)

const soundFailed = "não foi possível reproduzir o som do jogo"

// Options é o que um jogo entrega para ter som.
type Options struct {
	Enabled bool
	Dir     string       // onde estão os .wav; vazio: só o sino
	Beep    func()       // toca o sino do terminal
	Warn    func(string) // recebe o aviso de falha, no máximo um
}

// Player toca os sons. Só a goroutine do jogo o usa.
type Player struct{ player *kit.Player }

// New cria o som da partida.
func New(opts Options) *Player {
	return &Player{player: kit.New(kitOptions(opts))}
}

func kitOptions(opts Options) kit.Options {
	return kit.Options{
		Dir: opts.Dir, Volume: volume(opts.Enabled), FailureMessage: soundFailed,
		Beep: opts.Beep, Warn: opts.Warn,
	}
}

// volume traduz o liga e desliga dos jogos: ligado toca no volume do sistema.
func volume(enabled bool) int {
	if enabled {
		return kit.SystemVolume
	}
	return 0
}

// SetEnabled liga ou desliga os próximos sons.
func (p *Player) SetEnabled(enabled bool) { p.player.SetVolume(volume(enabled)) }

// Play toca o som, sem esperar.
func (p *Player) Play(effect Effect) { p.player.Play(effect) }

// Finish espera os sons terminarem por até grace e encerra o que sobrar.
func (p *Player) Finish(grace time.Duration) { p.player.Finish(grace) }
