package snake

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/hatus/go-libs/tui/canvas"
	"github.com/hatus/go-libs/tui/screentest"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/loop"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/sound"
	"github.com/hatus/games-cli/internal/ui"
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
	fixture := &fixture{t: t, now: time.Unix(1_700_000_000, 0)}
	fixture.term, fixture.screen = screentest.New(t, o.cols, o.rows)
	cfg, warnings := config.Load("", gameName, Schema())
	check(t, len(warnings), 0, "avisos da config padrão")
	cfg["sound"] = false
	cfg["resume_seconds"] = 0
	if o.config != nil {
		o.config(cfg)
	}
	env := game.Env{Config: cfg, Warn: func(text string) { fixture.warnings = append(fixture.warnings, text) }}
	if !o.noStore {
		store, err := score.Open(filepath.Join(t.TempDir(), "scores.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		fixture.store, env.Store = store, store
	}
	fixture.session = newSession(canvas.New(fixture.screen), env, deps{
		now:  func() time.Time { return fixture.now },
		rand: first,
		beep: func() { fixture.bells++ },
	})
	return fixture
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
			fixture := newFixture(t, options{})
			fixture.scored(3)
			quits := fixture.send(tc.events...)
			if len(quits) != len(tc.quits) {
				t.Fatalf("%d respostas, esperava %d", len(quits), len(tc.quits))
			}
			for i := range quits {
				check(t, quits[i], tc.quits[i], "sair no evento")
			}
			check(t, len(fixture.saved()), tc.saved, "partidas gravadas")
		})
	}
}

func TestLeaveRecordsAbandonedGame(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.scored(3)
	fixture.send(input.Quit, input.Enter)
	saved := fixture.saved()
	check(t, saved[0].Score, 3, "pontos gravados")
	for _, want := range []string{`"abandoned":1`, `"scoring":2`, `"wrap":0`, `"level":1`, `"fruits":0`} {
		if !strings.Contains(saved[0].Meta, want) {
			t.Errorf("meta %s não tem %s", saved[0].Meta, want)
		}
	}
}

func TestLeaveWithoutPointsRecordsNothing(t *testing.T) {
	fixture := newFixture(t, options{})
	check(t, fixture.send(input.Interrupt)[0], true, "^C sai")
	check(t, len(fixture.saved()), 0, "partidas gravadas")
}

func TestLeaveWithoutStore(t *testing.T) {
	fixture := newFixture(t, options{noStore: true})
	fixture.scored(3)
	check(t, fixture.send(input.Interrupt)[0], true, "^C sai")
	check(t, len(fixture.warnings), 0, "avisos")
	if !strings.Contains(fixture.screenText(), "Recordes indisponíveis") {
		t.Error("sem banco, o painel deveria avisar")
	}
}

func TestEOFLeavesWithoutRecording(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.scored(3)
	check(t, fixture.send(input.EOF)[0], true, "EOF sai")
	check(t, len(fixture.saved()), 0, "partidas gravadas")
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
			fixture := newFixture(t, options{})
			for _, kind := range tc.events {
				fixture.send(kind)
			}
			check(t, fixture.state(), tc.want, "estado")
		})
	}
}

func TestPauseOnFocusOutCanBeDisabled(t *testing.T) {
	fixture := newFixture(t, options{config: func(cfg config.Values) { cfg["pause_on_focus_out"] = false }})
	fixture.send(input.FocusOut)
	check(t, fixture.state(), "resuming", "estado")
	fixture.send(input.Quit, input.FocusIn, input.Esc)
	check(t, fixture.state(), "resuming", "estado depois do modal")
}

func TestStartingCountdownThenRunning(t *testing.T) {
	fixture := newFixture(t, options{config: func(cfg config.Values) { cfg["resume_seconds"] = 3 }})
	if text := fixture.screenText(); !strings.Contains(text, "Começa em 3") {
		t.Errorf("a partida começa na contagem:\n%s", text)
	}
	fixture.now = fixture.now.Add(4 * time.Second)
	fixture.session.Update()
	check(t, fixture.state(), "running", "depois da contagem")
	fixture.screenText() // a tela vista em andamento encerra o "Começa em"
	fixture.send(input.PauseToggle)
	fixture.send(input.PauseToggle)
	if text := fixture.screenText(); !strings.Contains(text, "Retoma em") {
		t.Errorf("depois de pausar, a contagem é de retomada:\n%s", text)
	}
}

func TestTurnWorksDuringCountdownButNotWhenPaused(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.send(input.Up)
	fixture.tick()
	check(t, fixture.session.game.Direction(), Up, "virou na contagem")
	fixture.send(input.PauseToggle)
	fixture.send(input.Left)
	fixture.tick()
	check(t, fixture.session.game.Direction(), Up, "virou pausado")
}

func TestDeathRecordsAndShowsGameOver(t *testing.T) {
	fixture := newFixture(t, options{cols: 22, rows: 12})
	fixture.send(input.Up) // sem tempo para a contagem: o relógio manual não corre
	for range 20 {
		if fixture.session.over != nil {
			break
		}
		fixture.tick()
	}
	if fixture.session.over == nil {
		t.Fatal("a cobrinha deveria ter batido na parede")
	}
	check(t, fixture.state(), "paused:user", "estado no fim de jogo")
	// morrer grava a partida mesmo sem pontos, mas zero nunca é recorde
	check(t, len(fixture.saved()), 1, "partidas gravadas")
	check(t, fixture.session.over.NewBest, false, "recorde novo")
}

func TestNewBestOnlyWhenBeatingRecord(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.scored(5)
	fixture.session.finish(Died)
	if !fixture.session.over.NewBest {
		t.Error("5 pontos num banco vazio é recorde")
	}
	fixture.session.newGame()
	check(t, fixture.session.best.Exists, true, "o recorde foi lido")
	check(t, fixture.session.best.Points, 5, "recorde anterior")
	fixture.scored(5)
	fixture.session.finish(Died)
	if fixture.session.over.NewBest {
		t.Error("empatar o recorde não é recorde novo")
	}
	fixture.session.newGame()
	fixture.scored(0)
	fixture.session.finish(Died)
	if fixture.session.over.NewBest {
		t.Error("zero ponto nunca é recorde")
	}
	check(t, len(fixture.saved()), 3, "partidas gravadas")
}

func TestUnknownBestNeverClaimsRecord(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.session.best.Err = errors.New("banco fechado") // a leitura do recorde falhou
	fixture.scored(5)
	fixture.session.finish(Died)
	if fixture.session.over.NewBest {
		t.Error("sem ler o recorde anterior, não dá para dizer que este é novo")
	}
	check(t, len(fixture.saved()), 1, "a partida ainda é gravada")
}

func TestFinishFillsTop(t *testing.T) {
	fixture := newFixture(t, options{})
	if len(fixture.session.top) != 0 || fixture.session.top == nil {
		t.Errorf("banco vazio deveria dar ranking vazio, não nil: %#v", fixture.session.top)
	}
	fixture.scored(7)
	fixture.session.finish(Won)
	check(t, fixture.session.over.Won, true, "vitória")
	check(t, len(fixture.session.top), 1, "ranking depois da partida")
	check(t, fixture.session.top[0].Score, 7, "pontos no ranking")
}

func TestRestartAfterGameOver(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.scored(2)
	fixture.session.finish(Died)
	fixture.send(input.Restart)
	if fixture.session.over != nil || fixture.session.game.Score() != 0 {
		t.Fatal("r deveria começar outra partida")
	}
	check(t, fixture.state(), "resuming", "contagem da nova partida")
}

func TestRestartWaitsForRoomWhenTerminalShrank(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.scored(2)
	fixture.session.finish(Died)
	fixture.send(resize{16, 8}, input.Restart)
	if fixture.session.game != nil || !fixture.session.isRestarting {
		t.Fatal("sem espaço, a nova partida espera")
	}
	check(t, fixture.state(), "paused:small", "estado")
	fixture.send(resize{80, 24})
	if fixture.session.game == nil || fixture.session.isRestarting {
		t.Fatal("com espaço, a nova partida começa")
	}
	check(t, fixture.state(), "resuming", "estado")
}

func TestSmallTerminal(t *testing.T) {
	fixture := newFixture(t, options{cols: 16, rows: 8})
	check(t, fixture.state(), "paused:small", "estado")
	if text := fixture.screenText(); !strings.Contains(text, "pequeno") {
		t.Errorf("deveria avisar do terminal pequeno:\n%s", text)
	}
	fixture.send(resize{80, 24})
	check(t, fixture.state(), "resuming", "estado depois de crescer")
	fixture.send(resize{16, 8})
	check(t, fixture.state(), "paused:small", "estado depois de encolher")
}

func TestPauseKeyOnSmallBoardBecomesSmallPause(t *testing.T) {
	fixture := newFixture(t, options{config: func(cfg config.Values) { cfg["board"] = "30x20" }})
	fixture.send(input.PauseToggle) // pausa manual
	fixture.send(resize{30, 12})
	fixture.send(input.PauseToggle) // retoma, mas o tabuleiro não cabe
	check(t, fixture.state(), "paused:small", "estado")
}

func TestSoundOnEatAndDeath(t *testing.T) {
	fixture := newFixture(t, options{config: func(cfg config.Values) { cfg["sound"] = true }})
	fruit, _ := fixture.session.game.Fruit()
	fixture.session.game.body = []Point{{fruit.X + 1, fruit.Y}, {fruit.X + 2, fruit.Y}, {fruit.X + 3, fruit.Y}}
	fixture.session.game.dir = Left
	fixture.tick()
	check(t, fixture.bells, 1, "sinos ao comer")
	check(t, fixture.session.game.Score(), 1, "pontos")
}

// recordedSound anota o que a sessão pediu ao som, sem tocar nada.
type recordedSound struct {
	effects   []string
	isEnabled bool
}

func (r *recordedSound) Play(effect sound.Effect) { r.effects = append(r.effects, string(effect)) }
func (r *recordedSound) SetEnabled(enabled bool)  { r.isEnabled = enabled }
func (r *recordedSound) Finish(time.Duration)     {}

// eatOnce põe a cobrinha ao lado da fruta e anda um passo.
func (f *fixture) eatOnce() {
	fruit, _ := f.session.game.Fruit()
	f.session.game.body = []Point{{fruit.X + 1, fruit.Y}, {fruit.X + 2, fruit.Y}, {fruit.X + 3, fruit.Y}}
	f.session.game.dir = Left
	f.tick()
}

// die põe a cobrinha virada para a parede e anda um passo.
func (f *fixture) die() {
	f.session.game.body = []Point{{0, 0}, {1, 0}, {2, 0}}
	f.session.game.dir = Left
	f.tick()
}

// Encher o tabuleiro não se monta por teclas: o som da vitória é testado direto.
func TestSoundOnWin(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.session.over = &ui.Result{}
	check(t, fixture.session.endEffect(Won), sound.Eat(sound.EatSteps), "som da vitória")
}

func TestSoundByMoment(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		setup func(*fixture)
		play  func(*fixture)
		want  sound.Effect
	}{
		{"primeira fruta", func(*fixture) {}, (*fixture).eatOnce, sound.Eat(1)},
		{"quinta fruta do nível", func(f *fixture) { f.session.game.fruits = 4 }, (*fixture).eatOnce, sound.Eat(5)},
		{"primeira fruta do nível 2", func(f *fixture) { f.session.game.fruits = 10 }, (*fixture).eatOnce, sound.Eat(1)},
		{"fruta que muda o nível", func(f *fixture) { f.session.game.fruits = 9 }, (*fixture).eatOnce, sound.LevelUp},
		{"fim batendo o recorde", func(f *fixture) {
			f.session.best = score.Best{Points: 4, Exists: true}
			f.scored(5)
		}, (*fixture).die, sound.Record},
		{"fim sem bater o recorde", func(f *fixture) {
			f.session.best = score.Best{Points: 5, Exists: true}
			f.scored(5)
		}, (*fixture).die, sound.Died},
		{"fim com o recorde incerto", func(f *fixture) {
			f.session.best.Err = errors.New("banco fechado")
			f.scored(5)
		}, (*fixture).die, sound.Died},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(t, options{config: func(cfg config.Values) {
				cfg[soundKey] = true
				cfg[wrapWallsKey] = false
			}})
			recorded := &recordedSound{}
			fixture.session.sound = recorded
			testCase.setup(fixture)
			testCase.play(fixture)
			check(t, strings.Join(recorded.effects, " "), string(testCase.want), "sons tocados")
		})
	}
}

func TestPlayedTimeIsRoundedToSeconds(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.session.played = 94*time.Second + 600*time.Millisecond
	fixture.scored(1)
	fixture.session.finish(Died)
	check(t, fixture.saved()[0].DurationS, 95, "duração gravada")
}

func TestTickFollowsLevel(t *testing.T) {
	fixture := newFixture(t, options{})
	check(t, fixture.session.tick, time.Second/8, "tick inicial")
	fixture.session.game.fruits = 9
	fruit, _ := fixture.session.game.Fruit()
	fixture.session.game.body = []Point{{fruit.X + 1, fruit.Y}, {fruit.X + 2, fruit.Y}, {fruit.X + 3, fruit.Y}}
	fixture.session.game.dir = Left
	fixture.tick()
	check(t, fixture.session.game.Level(), 2, "nível")
	check(t, fixture.session.tick, time.Second/9, "tick no nível 2")
}
