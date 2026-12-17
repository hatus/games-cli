// Package loop controla o tick fixo e os estados de pausa de uma partida.
//
// Sair da pausa sempre passa pela contagem (Resuming). Se o tick atrasar muito
// (processo suspenso), os ticks perdidos não são compensados.
package loop

import (
	"time"

	"github.com/hatus/games-cli/internal/input"
)

// State é o estado da partida.
type State int

// Estados.
const (
	Running State = iota
	Paused
	Resuming // contagem antes de voltar a andar
)

// Reason é o motivo da pausa. O valor maior é o mais forte: uma pausa só troca
// de motivo para um mais forte, e assim o focus-in não desfaz a pausa manual.
type Reason int

// Motivos de pausa.
const (
	NoReason Reason = iota
	Focus           // focus-out; o focus-in retoma
	Small           // terminal pequeno demais; o jogo retoma quando cabe
	User            // p, espaço ou P; só p e espaço retomam
)

// AnyReason pede a Resume que saia de qualquer pausa.
const AnyReason = NoReason

// maxLag é o atraso a partir do qual os ticks perdidos são descartados.
const maxLag = time.Second

// Loop é o relógio de uma partida.
type Loop struct {
	tick      time.Duration
	countdown time.Duration
	now       func() time.Time
	state     State
	reason    Reason
	next      time.Time // próximo tick
	resumeAt  time.Time // fim da contagem
}

// New começa rodando. countdown é a duração da contagem de retomada, e now é o
// relógio (time.Now fora dos testes).
func New(tick, countdown time.Duration, now func() time.Time) *Loop {
	return &Loop{tick: tick, countdown: countdown, now: now, next: now().Add(tick)}
}

// State diz o estado atual.
func (l *Loop) State() State { return l.state }

// Reason diz o motivo da pausa; NoReason fora dela.
func (l *Loop) Reason() Reason { return l.reason }

// SetTick muda o intervalo a partir do próximo tick.
func (l *Loop) SetTick(tick time.Duration) { l.tick = tick }

// Pause pausa pelo motivo dado, ou mantém o atual se for tão forte quanto.
func (l *Loop) Pause(reason Reason) {
	if l.state == Paused && l.reason >= reason {
		return
	}
	l.state = Paused
	l.reason = reason
}

// Resume sai da pausa daquele motivo (ou de qualquer uma, com AnyReason) e começa a
// contagem. Devolve falso se não havia o que retomar.
func (l *Loop) Resume(reason Reason) bool {
	isOtherReason := reason != AnyReason && l.reason != reason
	if l.state != Paused || isOtherReason {
		return false
	}
	l.state = Resuming
	l.reason = NoReason
	l.resumeAt = l.now().Add(l.countdown)
	return true
}

// Handle trata os eventos de pausa e de foco. Devolve falso para os outros.
func (l *Loop) Handle(kind input.Kind) bool {
	switch kind {
	case input.PauseToggle:
		if !l.Resume(AnyReason) {
			l.Pause(User)
		}
	case input.Pause:
		l.Pause(User)
	case input.FocusOut:
		l.Pause(Focus)
	case input.FocusIn:
		l.Resume(Focus)
	default:
		return false
	}
	return true
}

// Countdown são os segundos que faltam na contagem, arredondados para cima.
func (l *Loop) Countdown() int {
	if l.state != Resuming {
		return 0
	}
	left := max(l.resumeAt.Sub(l.now()), 0)
	return int((left + time.Second - 1) / time.Second)
}

// Advance diz se um tick do jogo venceu agora, no máximo um por chamada. A
// chamada que encerra a contagem não conta como tick.
func (l *Loop) Advance() bool {
	now := l.now()
	if l.state == Resuming && !now.Before(l.resumeAt) {
		l.state = Running
		l.next = now.Add(l.tick)
		return false
	}
	if l.state != Running || now.Before(l.next) {
		return false
	}
	l.next = l.next.Add(l.tick)
	if now.Sub(l.next) > maxLag {
		l.next = now.Add(l.tick)
	}
	return true
}

// Timeout é quanto falta para algo mudar sozinho: o tick ou o próximo segundo da
// contagem.
func (l *Loop) Timeout() time.Duration {
	switch l.state {
	case Running:
		return max(l.next.Sub(l.now()), 0)
	case Resuming:
		left := l.resumeAt.Sub(l.now())
		if left <= 0 {
			return 0
		}
		if fraction := left % time.Second; fraction > 0 {
			return fraction
		}
	}
	return time.Second
}
