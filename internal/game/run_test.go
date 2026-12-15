package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/screentest"
)

// fakeSession anota o que o laço chama, na ordem.
type fakeSession struct {
	calls    []string
	timeout  time.Duration
	onUpdate func()
}

func (f *fakeSession) Draw()                  { f.calls = append(f.calls, "draw") }
func (f *fakeSession) Resize()                { f.calls = append(f.calls, "resize") }
func (f *fakeSession) Timeout() time.Duration { return f.timeout }

func (f *fakeSession) Update() {
	f.calls = append(f.calls, "update")
	f.onUpdate()
}

func (f *fakeSession) HandleEvent(event input.Event) (quit bool) {
	names := map[input.Kind]string{input.Up: "up", input.Down: "down", input.Quit: "quit", input.EOF: "eof"}
	f.calls = append(f.calls, names[event.Kind])
	return event.Kind == input.Quit || event.Kind == input.EOF
}

// runWith roda o laço com os eventos já na fila e devolve o que a sessão viu. O
// primeiro Update cancela o contexto, o que encerra o laço.
func runWith(t *testing.T, timeout time.Duration, events ...tcell.Event) (calls []string, gone bool) {
	t.Helper()
	_, screen := screentest.New(t, 80, 24)
	queue := screen.EventQ()
	for len(queue) > 0 { // o que o terminal mandou ao iniciar
		<-queue
	}
	for _, event := range events {
		queue <- event
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	session := &fakeSession{timeout: timeout, onUpdate: cancel}
	gone = Run(ctx, screen, session, input.Translate)
	return session.calls, gone
}

func key(code tcell.Key, text string) tcell.Event {
	return tcell.NewEventKey(code, text, tcell.ModNone)
}

func TestRun(t *testing.T) {
	up, down, quit := key(tcell.KeyUp, ""), key(tcell.KeyDown, ""), key(tcell.KeyRune, "q")
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		events  []tcell.Event
		want    []string
		gone    bool
	}{
		{
			name: "trata a fila inteira antes de andar o relógio", timeout: time.Hour,
			events: []tcell.Event{up, down},
			want:   []string{"draw", "up", "down", "update", "draw"},
		},
		{
			name: "sai no meio da fila sem tratar o resto", timeout: time.Hour,
			events: []tcell.Event{up, quit, down},
			want:   []string{"draw", "up", "quit"},
		},
		{
			name: "diz que a tela fechou", timeout: time.Hour,
			events: []tcell.Event{nil},
			want:   []string{"draw", "eof"},
			gone:   true,
		},
		{
			name: "resize não vira tecla", timeout: time.Hour,
			events: []tcell.Event{tcell.NewEventResize(80, 24)},
			want:   []string{"draw", "resize", "update", "draw"},
		},
		{
			name: "o prazo do relógio anda sem evento", timeout: time.Millisecond,
			want: []string{"draw", "update", "draw"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, gone := runWith(t, tc.timeout, tc.events...)
			if !slices.Equal(calls, tc.want) {
				t.Errorf("chamadas = %v, esperava %v", calls, tc.want)
			}
			if gone != tc.gone {
				t.Errorf("gone = %v, esperava %v", gone, tc.gone)
			}
		})
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	_, screen := screentest.New(t, 80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session := &fakeSession{timeout: time.Hour, onUpdate: func() {}}
	done := make(chan bool, 1)
	go func() { done <- Run(ctx, screen, session, input.Translate) }()
	select {
	case gone := <-done:
		if gone {
			t.Error("cancelar não é a tela fechar")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run não voltou com o contexto cancelado")
	}
}
