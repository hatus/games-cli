package loop

import (
	"testing"
	"time"

	"github.com/hatus/games-cli/internal/input"
)

const tick = 100 * time.Millisecond

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newLoop() (*Loop, *clock) {
	fakeClock := &clock{t: time.Unix(100, 0)}
	return New(tick, 3*time.Second, fakeClock.now), fakeClock
}

func wantState(t *testing.T, l *Loop, state State, reason Reason, step string) {
	t.Helper()
	if l.State() != state || l.Reason() != reason {
		t.Errorf("%s: estado %d motivo %d, quero %d e %d", step, l.State(), l.Reason(), state, reason)
	}
}

// finishCountdown leva uma contagem em andamento até o fim.
func finishCountdown(l *Loop, fakeClock *clock) {
	fakeClock.advance(3 * time.Second)
	l.Advance()
}

func TestTick(t *testing.T) {
	l, fakeClock := newLoop()
	wantState(t, l, Running, NoReason, "começo")
	if l.Advance() {
		t.Error("tick antes da hora")
	}
	fakeClock.advance(tick)
	if !l.Advance() || l.Advance() {
		t.Error("quero um e só um tick")
	}
	fakeClock.advance(10 * time.Second)
	if !l.Advance() || l.Advance() {
		t.Error("depois de suspenso, os ticks perdidos não se acumulam")
	}
}

func TestShortLagIsMadeUp(t *testing.T) {
	l, fakeClock := newLoop()
	fakeClock.advance(3 * tick)
	for i := range 3 {
		if !l.Advance() {
			t.Fatalf("faltou o tick %d", i+1)
		}
	}
	if l.Advance() {
		t.Error("tick a mais")
	}
}

func TestFocusPauseAndCountdown(t *testing.T) {
	l, fakeClock := newLoop()
	l.Handle(input.FocusOut)
	wantState(t, l, Paused, Focus, "focus-out")
	fakeClock.advance(5 * time.Second)
	if l.Advance() {
		t.Error("pausado não anda")
	}
	l.Handle(input.FocusIn)
	wantState(t, l, Resuming, NoReason, "focus-in")
	if got := l.Countdown(); got != 3 {
		t.Errorf("contagem %d, quero 3", got)
	}
	fakeClock.advance(1500 * time.Millisecond)
	if got := l.Countdown(); got != 2 {
		t.Errorf("contagem %d, quero 2", got)
	}
	if got := l.Timeout(); got != 500*time.Millisecond {
		t.Errorf("timeout %v, quero 500ms", got)
	}
	if l.Advance() {
		t.Error("contando não anda")
	}
	fakeClock.advance(1500 * time.Millisecond)
	if l.Advance() {
		t.Error("o fim da contagem não é um tick")
	}
	wantState(t, l, Running, NoReason, "fim da contagem")
	fakeClock.advance(tick)
	if !l.Advance() {
		t.Error("não andou depois da contagem")
	}
}

func TestUserPauseSurvivesFocus(t *testing.T) {
	l, fakeClock := newLoop()
	l.Handle(input.PauseToggle)
	wantState(t, l, Paused, User, "p")
	l.Handle(input.FocusOut)
	l.Handle(input.FocusIn)
	wantState(t, l, Paused, User, "focus-in")
	l.Handle(input.PauseToggle)
	wantState(t, l, Resuming, NoReason, "p de novo")

	finishCountdown(l, fakeClock)
	l.Handle(input.FocusOut)
	l.Handle(input.Pause)
	wantState(t, l, Paused, User, "P promove a pausa")
	l.Handle(input.Pause)
	l.Handle(input.FocusIn)
	wantState(t, l, Paused, User, "P é idempotente")

	l.Handle(input.PauseToggle)
	l.Handle(input.Pause)
	wantState(t, l, Paused, User, "P na contagem")
}

func TestSmallOnlyLeavesWithSmall(t *testing.T) {
	l, _ := newLoop()
	l.Pause(Small)
	l.Handle(input.FocusIn)
	wantState(t, l, Paused, Small, "focus-in")
	if l.Resume(Focus) {
		t.Error("Resume(Focus) tirou de Small")
	}
	if !l.Resume(Small) {
		t.Error("Resume(Small) não tirou")
	}
}

func TestTimeout(t *testing.T) {
	l, fakeClock := newLoop()
	if got := l.Timeout(); got != tick {
		t.Errorf("rodando: %v, quero %v", got, tick)
	}
	fakeClock.advance(time.Second)
	if got := l.Timeout(); got != 0 {
		t.Errorf("tick vencido: %v, quero 0", got)
	}
	l.Pause(User)
	if got := l.Timeout(); got != time.Second {
		t.Errorf("pausado: %v, quero 1s", got)
	}
	l.Resume(AnyReason)
	if got := l.Timeout(); got != time.Second {
		t.Errorf("segundo cheio da contagem: %v, quero 1s", got)
	}
}

func TestNoCountdown(t *testing.T) {
	fakeClock := &clock{t: time.Unix(100, 0)}
	l := New(tick, 0, fakeClock.now)
	l.Pause(User)
	l.Resume(AnyReason)
	l.Advance()
	wantState(t, l, Running, NoReason, "contagem zero")
}

func TestSetTick(t *testing.T) {
	l, fakeClock := newLoop()
	l.SetTick(tick / 2)
	fakeClock.advance(tick)
	l.Advance() // o tick já marcado
	fakeClock.advance(tick / 2)
	if !l.Advance() {
		t.Error("o novo intervalo não valeu")
	}
}

func TestGameEventsAreNotConsumed(t *testing.T) {
	l, _ := newLoop()
	if l.Handle(input.Up) {
		t.Error("seta consumida pelo loop")
	}
}
