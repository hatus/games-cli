package snake

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/loop"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/screentest"
)

// fixture é uma partida numa tela simulada, com banco temporário e relógio manual.
type fixture struct {
	t        *testing.T
	term     vt.MockTerm
	screen   tcell.Screen
	session  *Session
	store    *score.Store
	warnings []string
	now      time.Time
	bells    int
}

// resize is a [colunas, linhas] que muda o tamanho da tela no meio do teste.
type resize [2]int

type options struct {
	cols, rows int
	noStore    bool
	config     func(config.Values)
}

func newFixture(t *testing.T, o options) *fixture {
	t.Helper()
	if o.cols == 0 {
		o.cols, o.rows = 80, 24
	}
	f := &fixture{t: t, now: time.Unix(1_700_000_000, 0)}
	f.term, f.screen = screentest.New(t, o.cols, o.rows)
	cfg, warnings := config.Load("", gameName, Schema())
	check(t, len(warnings), 0, "avisos da config padrão")
	cfg["sound"] = false
	cfg["resume_seconds"] = 0
	if o.config != nil {
		o.config(cfg)
	}
	env := game.Env{Config: cfg, Warn: func(text string) { f.warnings = append(f.warnings, text) }}
	if !o.noStore {
		store, err := score.Open(filepath.Join(t.TempDir(), "scores.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		f.store, env.Store = store, store
	}
	f.session = newSession(canvas.New(f.screen), env, deps{
		now:  func() time.Time { return f.now },
		rand: first,
		beep: func() { f.bells++ },
	})
	return f
}

// send aplica eventos na ordem e devolve o que cada evento do teclado respondeu.
// Os resize mudam o tamanho da tela.
func (f *fixture) send(events ...any) []bool {
	f.t.Helper()
	var quits []bool
	for _, ev := range events {
		switch ev := ev.(type) {
		case input.Kind:
			quits = append(quits, f.session.HandleEvent(input.Event{Kind: ev}))
		case resize:
			f.resize(ev[0], ev[1])
		default:
			f.t.Fatalf("evento de teste inválido: %T", ev)
		}
	}
	return quits
}

func (f *fixture) resize(cols, rows int) {
	f.t.Helper()
	f.term.SetSize(vt.Coord{X: vt.Col(cols), Y: vt.Row(rows)})
	for {
		select {
		case ev := <-f.screen.EventQ():
			if _, ok := ev.(*tcell.EventResize); ok {
				f.screen.Sync()
				f.session.Resize()
				return
			}
		case <-time.After(2 * time.Second):
			f.t.Fatal("a tela não avisou o novo tamanho")
		}
	}
}

// scored dá pontos à partida, como se a cobrinha tivesse comido.
func (f *fixture) scored(points int) {
	f.session.game.score = points
}

// state é a pausa como "paused:user", "resuming" ou "running".
func (f *fixture) state() string {
	switch f.session.loop.State() {
	case loop.Resuming:
		return "resuming"
	case loop.Running:
		return "running"
	}
	return "paused:" + map[loop.Reason]string{loop.Focus: "focus", loop.Small: "small", loop.User: "user"}[f.session.loop.Reason()]
}

// screenText é a tela inteira como texto.
func (f *fixture) screenText() string {
	f.session.Draw()
	return strings.Join(rows(f.session.canvas), "\n")
}

// saved são as partidas gravadas no banco.
func (f *fixture) saved() []score.Entry {
	f.t.Helper()
	entries, err := f.store.Top(gameName, 100)
	if err != nil {
		f.t.Fatal(err)
	}
	return entries
}

// tick anda a cobrinha um passo, sem esperar o relógio.
func (f *fixture) tick() { f.session.step() }

func TestLeaveConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		events []any
		quits  []bool
		saved  int
	}{
		{"q pede confirmação", []any{input.Quit}, []bool{false}, 0},
		{"q repetido não confirma", []any{input.Quit, input.Quit}, []bool{false, false}, 0},
		{"enter confirma e grava", []any{input.Quit, input.Enter}, []bool{false, true}, 1},
		{"enter não confirma com o diálogo oculto", []any{input.Quit, resize{16, 8}, input.Enter}, []bool{false, false}, 0},
		{"enter volta a confirmar quando o diálogo cabe", []any{input.Quit, resize{16, 8}, resize{80, 24}, input.Enter}, []bool{false, true}, 1},
		{"esc cancela e o próximo q pergunta de novo", []any{input.Quit, input.Esc, input.Quit}, []bool{false, false, false}, 0},
		{"q na ajuda também pede confirmação", []any{input.Help, input.Quit, input.Enter}, []bool{false, false, true}, 1},
		{"^C sai direto e grava", []any{input.Interrupt}, []bool{true}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, options{})
			f.scored(3)
			quits := f.send(tc.events...)
			if len(quits) != len(tc.quits) {
				t.Fatalf("%d respostas, esperava %d", len(quits), len(tc.quits))
			}
			for i := range quits {
				check(t, quits[i], tc.quits[i], "sair no evento")
			}
			check(t, len(f.saved()), tc.saved, "partidas gravadas")
		})
	}
}

func TestLeaveRecordsAbandonedGame(t *testing.T) {
	f := newFixture(t, options{})
	f.scored(3)
	f.send(input.Quit, input.Enter)
	saved := f.saved()
	check(t, saved[0].Score, 3, "pontos gravados")
	for _, want := range []string{`"abandoned":1`, `"scoring":2`, `"wrap":0`, `"level":1`, `"fruits":0`} {
		if !strings.Contains(saved[0].Meta, want) {
			t.Errorf("meta %s não tem %s", saved[0].Meta, want)
		}
	}
}

func TestLeaveWithoutPointsRecordsNothing(t *testing.T) {
	f := newFixture(t, options{})
	check(t, f.send(input.Interrupt)[0], true, "^C sai")
	check(t, len(f.saved()), 0, "partidas gravadas")
}

func TestLeaveWithoutStore(t *testing.T) {
	f := newFixture(t, options{noStore: true})
	f.scored(3)
	check(t, f.send(input.Interrupt)[0], true, "^C sai")
	check(t, len(f.warnings), 0, "avisos")
	if !strings.Contains(f.screenText(), "Recordes indisponíveis") {
		t.Error("sem banco, o painel deveria avisar")
	}
}

func TestEOFLeavesWithoutRecording(t *testing.T) {
	f := newFixture(t, options{})
	f.scored(3)
	check(t, f.send(input.EOF)[0], true, "EOF sai")
	check(t, len(f.saved()), 0, "partidas gravadas")
}

func TestModalRestoresPreviousPause(t *testing.T) {
	for _, tc := range []struct {
		name   string
		events []input.Kind
		want   string
	}{
		{"ajuda mantém a pausa manual", []input.Kind{input.PauseToggle, input.Help, input.Help}, "paused:user"},
		{"cancelar a saída mantém a pausa manual", []input.Kind{input.PauseToggle, input.Quit, input.Esc}, "paused:user"},
		{"ajuda mantém a pausa por foco", []input.Kind{input.FocusOut, input.Help, input.Esc}, "paused:focus"},
		{"cancelar a saída mantém a pausa por foco", []input.Kind{input.FocusOut, input.Quit, input.Esc}, "paused:focus"},
		{"foco de volta com o modal aberto retoma", []input.Kind{input.FocusOut, input.Quit, input.FocusIn, input.Esc}, "resuming"},
		{"trocar de modal não vira pausa manual", []input.Kind{input.Help, input.Quit, input.Esc}, "resuming"},
		{"p fecha a saída", []input.Kind{input.Quit, input.PauseToggle}, "resuming"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, options{})
			for _, kind := range tc.events {
				f.send(kind)
			}
			check(t, f.state(), tc.want, "estado")
		})
	}
}

func TestPauseOnFocusOutCanBeDisabled(t *testing.T) {
	f := newFixture(t, options{config: func(c config.Values) { c["pause_on_focus_out"] = false }})
	f.send(input.FocusOut)
	check(t, f.state(), "resuming", "estado")
	f.send(input.Quit, input.FocusIn, input.Esc)
	check(t, f.state(), "resuming", "estado depois do modal")
}

func TestStartingCountdownThenRunning(t *testing.T) {
	f := newFixture(t, options{config: func(c config.Values) { c["resume_seconds"] = 3 }})
	if text := f.screenText(); !strings.Contains(text, "Começa em 3") {
		t.Errorf("a partida começa na contagem:\n%s", text)
	}
	f.now = f.now.Add(4 * time.Second)
	f.session.Update()
	check(t, f.state(), "running", "depois da contagem")
	f.screenText() // a tela vista em andamento encerra o "Começa em"
	f.send(input.PauseToggle)
	f.send(input.PauseToggle)
	if text := f.screenText(); !strings.Contains(text, "Retoma em") {
		t.Errorf("depois de pausar, a contagem é de retomada:\n%s", text)
	}
}

func TestTurnWorksDuringCountdownButNotWhenPaused(t *testing.T) {
	f := newFixture(t, options{})
	f.send(input.Up)
	f.tick()
	check(t, f.session.game.Direction(), Up, "virou na contagem")
	f.send(input.PauseToggle)
	f.send(input.Left)
	f.tick()
	check(t, f.session.game.Direction(), Up, "virou pausado")
}

func TestDeathRecordsAndShowsGameOver(t *testing.T) {
	f := newFixture(t, options{cols: 22, rows: 12})
	f.send(input.Up) // sem tempo para a contagem: o relógio manual não corre
	for range 20 {
		if f.session.over != nil {
			break
		}
		f.tick()
	}
	if f.session.over == nil {
		t.Fatal("a cobrinha deveria ter batido na parede")
	}
	check(t, f.state(), "paused:user", "estado no fim de jogo")
	// morrer grava a partida mesmo sem pontos, mas zero nunca é recorde
	check(t, len(f.saved()), 1, "partidas gravadas")
	check(t, f.session.over.NewBest, false, "recorde novo")
}

func TestNewBestOnlyWhenBeatingRecord(t *testing.T) {
	f := newFixture(t, options{})
	f.scored(5)
	f.session.finish(Died)
	if !f.session.over.NewBest {
		t.Error("5 pontos num banco vazio é recorde")
	}
	f.session.newGame()
	check(t, f.session.hasBest, true, "o recorde foi lido")
	check(t, f.session.best, 5, "recorde anterior")
	f.scored(5)
	f.session.finish(Died)
	if f.session.over.NewBest {
		t.Error("empatar o recorde não é recorde novo")
	}
	f.session.newGame()
	f.scored(0)
	f.session.finish(Died)
	if f.session.over.NewBest {
		t.Error("zero ponto nunca é recorde")
	}
	check(t, len(f.saved()), 3, "partidas gravadas")
}

func TestFinishFillsTop(t *testing.T) {
	f := newFixture(t, options{})
	if len(f.session.top) != 0 || f.session.top == nil {
		t.Errorf("banco vazio deveria dar ranking vazio, não nil: %#v", f.session.top)
	}
	f.scored(7)
	f.session.finish(Won)
	check(t, f.session.over.Won, true, "vitória")
	check(t, len(f.session.top), 1, "ranking depois da partida")
	check(t, f.session.top[0].Score, 7, "pontos no ranking")
}

func TestRestartAfterGameOver(t *testing.T) {
	f := newFixture(t, options{})
	f.scored(2)
	f.session.finish(Died)
	f.send(input.Restart)
	if f.session.over != nil || f.session.game.Score() != 0 {
		t.Fatal("r deveria começar outra partida")
	}
	check(t, f.state(), "resuming", "contagem da nova partida")
}

func TestRestartWaitsForRoomWhenTerminalShrank(t *testing.T) {
	f := newFixture(t, options{})
	f.scored(2)
	f.session.finish(Died)
	f.send(resize{16, 8}, input.Restart)
	if f.session.game != nil || !f.session.restarting {
		t.Fatal("sem espaço, a nova partida espera")
	}
	check(t, f.state(), "paused:small", "estado")
	f.send(resize{80, 24})
	if f.session.game == nil || f.session.restarting {
		t.Fatal("com espaço, a nova partida começa")
	}
	check(t, f.state(), "resuming", "estado")
}

func TestSmallTerminal(t *testing.T) {
	f := newFixture(t, options{cols: 16, rows: 8})
	check(t, f.state(), "paused:small", "estado")
	if text := f.screenText(); !strings.Contains(text, "pequeno") {
		t.Errorf("deveria avisar do terminal pequeno:\n%s", text)
	}
	f.send(resize{80, 24})
	check(t, f.state(), "resuming", "estado depois de crescer")
	f.send(resize{16, 8})
	check(t, f.state(), "paused:small", "estado depois de encolher")
}

func TestPauseKeyOnSmallBoardBecomesSmallPause(t *testing.T) {
	f := newFixture(t, options{config: func(c config.Values) { c["board"] = "30x20" }})
	f.send(input.PauseToggle) // pausa manual
	f.send(resize{30, 12})
	f.send(input.PauseToggle) // retoma, mas o tabuleiro não cabe
	check(t, f.state(), "paused:small", "estado")
}

func TestSoundOnEatAndDeath(t *testing.T) {
	f := newFixture(t, options{config: func(c config.Values) { c["sound"] = true }})
	f.session.sound.start = nil // sem afplay: o sino
	fruit, _ := f.session.game.Fruit()
	f.session.game.body = []Point{{fruit.X + 1, fruit.Y}, {fruit.X + 2, fruit.Y}, {fruit.X + 3, fruit.Y}}
	f.session.game.dir = Left
	f.tick()
	check(t, f.bells, 1, "sinos ao comer")
	check(t, f.session.game.Score(), 1, "pontos")
}

func TestPlayedTimeIsRoundedToSeconds(t *testing.T) {
	f := newFixture(t, options{})
	f.session.played = 94*time.Second + 600*time.Millisecond
	f.scored(1)
	f.session.finish(Died)
	check(t, f.saved()[0].DurationS, 95, "duração gravada")
}

func TestTickFollowsLevel(t *testing.T) {
	f := newFixture(t, options{})
	check(t, f.session.tick, time.Second/8, "tick inicial")
	f.session.game.fruits = 9
	fruit, _ := f.session.game.Fruit()
	f.session.game.body = []Point{{fruit.X + 1, fruit.Y}, {fruit.X + 2, fruit.Y}, {fruit.X + 3, fruit.Y}}
	f.session.game.dir = Left
	f.tick()
	check(t, f.session.game.Level(), 2, "nível")
	check(t, f.session.tick, time.Second/9, "tick no nível 2")
}
