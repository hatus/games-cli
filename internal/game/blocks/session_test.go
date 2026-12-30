package blocks

import (
	"path/filepath"
	"slices"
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
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/sound"
)

// fakeSound anota os sons.
type fakeSound struct{ played []sound.Effect }

func (f *fakeSound) Play(effect sound.Effect) { f.played = append(f.played, effect) }
func (f *fakeSound) Finish(time.Duration)     {}

// fixture é uma partida numa tela simulada, com banco temporário e relógio manual.
type fixture struct {
	t        *testing.T
	term     vt.MockTerm
	screen   tcell.Screen
	session  *Session
	store    *score.Store
	sound    *fakeSound
	warnings []string
	now      time.Time
}

type options struct {
	cols, rows int
	noStore    bool
	config     func(config.Values)
}

func newFixture(t *testing.T, opts options) *fixture {
	t.Helper()
	if opts.cols == 0 {
		opts.cols, opts.rows = 80, 24
	}
	fixture := &fixture{t: t, now: time.Unix(1_700_000_000, 0), sound: &fakeSound{}}
	fixture.term, fixture.screen = screentest.New(t, opts.cols, opts.rows)
	cfg, warnings := config.Load("", gameName, Schema())
	if len(warnings) > 0 {
		t.Fatalf("avisos da config padrão: %v", warnings)
	}
	cfg[soundKey] = false
	if opts.config != nil {
		opts.config(cfg)
	}
	env := game.Env{Config: cfg, Warn: func(text string) { fixture.warnings = append(fixture.warnings, text) }}
	if !opts.noStore {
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
		beep: func() {},
	})
	fixture.session.sound = fixture.sound
	return fixture
}

// send aplica as teclas na ordem e devolve o que a última respondeu.
func (f *fixture) send(kinds ...input.Kind) (quit bool) {
	for _, kind := range kinds {
		quit = f.session.HandleEvent(input.Event{Kind: kind})
	}
	return quit
}

func (f *fixture) choose(char rune) {
	f.session.HandleEvent(input.Event{Kind: input.Char, Rune: char})
}

func (f *fixture) resize(cols, rows int) {
	f.t.Helper()
	f.term.SetSize(vt.Coord{X: vt.Col(cols), Y: vt.Row(rows)})
	for {
		select {
		case event := <-f.screen.EventQ():
			if _, ok := event.(*tcell.EventResize); ok {
				f.screen.Sync()
				f.session.Resize()
				return
			}
		case <-time.After(2 * time.Second):
			f.t.Fatal("a tela não avisou o novo tamanho")
		}
	}
}

func (f *fixture) wait(seconds int) { f.now = f.now.Add(time.Duration(seconds) * time.Second) }

func (f *fixture) screenText() string {
	f.session.Draw()
	cols, rows := f.session.canvas.Size()
	var text strings.Builder
	for y := range rows {
		for x := range cols {
			glyph, _, _ := f.session.canvas.At(x, y)
			text.WriteString(glyph)
		}
		text.WriteString("\n")
	}
	return text.String()
}

func (f *fixture) saved() []score.Entry {
	f.t.Helper()
	entries, err := f.store.Top(gameName, 100)
	if err != nil {
		f.t.Fatal(err)
	}
	return entries
}

// losing deixa a partida a uma jogada do fim: a peça de uma célula cabe, e as
// outras não.
func (f *fixture) losing() {
	session := f.session
	session.game.board = stuckBoard(f.t)
	session.game.board[7][0] = NoColor // a jogada em (0,0) não completa nada
	session.game.board[0][1] = NoColor
	big := parsePiece(BigSquareColor, "###", "###", "###")
	session.game.tray = [TraySize]Piece{shapes[0], big, big}
	session.slot, session.cursor = 0, Point{0, 0}
}

func TestMoveStaysInside(t *testing.T) {
	f := newFixture(t, options{})
	f.session.game.tray[1] = parsePiece(RectangleColor, "###", "###")
	f.choose('2')
	for range 20 {
		f.send(input.Right, input.Down)
	}
	if want := (Point{Side - 3, Side - 2}); f.session.cursor != want {
		t.Errorf("cursor %v, quero %v", f.session.cursor, want)
	}
	for range 20 {
		f.send(input.Left, input.Up)
	}
	if want := (Point{}); f.session.cursor != want {
		t.Errorf("cursor %v, quero %v", f.session.cursor, want)
	}
}

func TestChoosingABiggerPiecePullsItInside(t *testing.T) {
	f := newFixture(t, options{})
	f.session.game.tray[2] = parsePiece(LineColor, "####")
	f.session.cursor = Point{7, 7}
	f.choose('3')
	if want := (Point{4, 7}); f.session.slot != 2 || f.session.cursor != want {
		t.Errorf("peça %d em %v, quero a 2 em %v", f.session.slot, f.session.cursor, want)
	}
}

func TestOnlyEnterAndPlaceDrop(t *testing.T) {
	for kind, want := range map[input.Kind]int{
		input.Enter: 1, input.Place: 1, input.PauseToggle: 0, input.Pause: 0, input.Esc: 0, input.Restart: 0, input.Settings: 0,
	} {
		f := newFixture(t, options{})
		f.send(kind)
		if got := f.session.game.Pieces(); got != want {
			t.Errorf("evento %d soltou %d peças, quero %d", kind, got, want)
		}
	}
}

func TestDropSelectsTheNextAvailablePiece(t *testing.T) {
	f := newFixture(t, options{})
	f.choose('2')
	f.send(input.Enter)
	if f.session.slot != 2 {
		t.Errorf("peça %d, quero a 2", f.session.slot)
	}
	f.choose('2') // já usada
	if f.session.slot != 2 {
		t.Error("escolheu uma peça já usada")
	}
	f.send(input.Right, input.Enter)
	if f.session.slot != 0 {
		t.Errorf("peça %d, quero a 0, dando a volta", f.session.slot)
	}
	f.choose('9')
	f.choose('0')
	f.choose('x')
	if f.session.slot != 0 {
		t.Error("uma tecla fora de 1 a 3 trocou a peça")
	}
}

func TestDropOnOccupiedDoesNothing(t *testing.T) {
	f := newFixture(t, options{})
	f.send(input.Enter, input.Enter)
	if got := f.session.game.Pieces(); got != 1 {
		t.Errorf("%d peças, quero 1", got)
	}
}

func TestQuitConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kinds []input.Kind
		quit  bool
		saved int
	}{
		{"q só pergunta", []input.Kind{input.Enter, input.Quit}, false, 0},
		{"enter sai e grava", []input.Kind{input.Enter, input.Quit, input.Enter}, true, 1},
		{"sem pontos não grava", []input.Kind{input.Quit, input.Enter}, true, 0},
		{"esc volta", []input.Kind{input.Enter, input.Quit, input.Esc}, false, 0},
		{"espaço volta", []input.Kind{input.Enter, input.Quit, input.Place}, false, 0},
		{"p volta", []input.Kind{input.Enter, input.Quit, input.PauseToggle}, false, 0},
		{"ctrl+c sai já", []input.Kind{input.Enter, input.Interrupt}, true, 1},
		{"ctrl+c com a pergunta aberta", []input.Kind{input.Enter, input.Quit, input.Interrupt}, true, 1},
		{"tela fechada não grava", []input.Kind{input.Enter, input.EOF}, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, options{})
			if quit := f.send(tc.kinds...); quit != tc.quit {
				t.Errorf("saiu: %v, quero %v", quit, tc.quit)
			}
			entries := f.saved()
			if len(entries) != tc.saved {
				t.Fatalf("%d partidas gravadas, quero %d", len(entries), tc.saved)
			}
			if tc.saved == 1 && entries[0].Meta != `{"abandoned":1,"lines":0,"pieces":1,"scoring":1}` {
				t.Errorf("meta %s", entries[0].Meta)
			}
			if f.session.game.Pieces() > 1 {
				t.Error("a tecla do modal soltou uma peça")
			}
		})
	}
}

func TestGameOverRecordsAndRestarts(t *testing.T) {
	f := newFixture(t, options{})
	f.losing()
	f.send(input.Enter)
	if f.session.over == nil || !f.session.over.NewBest {
		t.Fatalf("fim de jogo %+v, quero um recorde", f.session.over)
	}
	if !slices.Equal(f.sound.played, []sound.Effect{sound.Snap, sound.Record}) {
		t.Errorf("sons %v", f.sound.played)
	}
	if f.send(input.Enter, input.Help); f.session.modal != noModal {
		t.Error("abriu a ajuda no fim de jogo")
	}
	f.send(input.Restart)
	if f.session.over != nil || f.session.game.Score() != 0 || f.session.best.Points != 1 {
		t.Errorf("recomeço: fim %v, %d pontos, recorde %d", f.session.over, f.session.game.Score(), f.session.best.Points)
	}
	f.losing()
	f.send(input.Enter)
	if f.session.over.NewBest {
		t.Error("empatar não é recorde")
	}
	if last := f.sound.played[len(f.sound.played)-1]; last != sound.Died {
		t.Errorf("som %s, quero o da derrota", last)
	}
	if !f.send(input.Quit) {
		t.Error("q no fim de jogo sai sem perguntar")
	}
	if got := len(f.saved()); got != 2 {
		t.Errorf("%d partidas gravadas, quero 2", got)
	}
}

func TestRecordFromAnotherTerminalCounts(t *testing.T) {
	f := newFixture(t, options{})
	if _, err := f.store.Record(gameName, 50, 1, nil); err != nil { // outra partida, durante esta
		t.Fatal(err)
	}
	f.losing()
	f.send(input.Enter)
	if f.session.over == nil || f.session.over.NewBest || f.session.best.Points != 50 {
		t.Errorf("fim %+v, recorde %d, quero 50 e nenhum recorde novo", f.session.over, f.session.best.Points)
	}
}

func TestSnapOnlyWhenThePieceFits(t *testing.T) {
	f := newFixture(t, options{})
	f.send(input.Enter, input.Enter) // a segunda cai sobre a primeira
	f.send(input.Right, input.Place)
	if want := []sound.Effect{sound.Snap, sound.Snap}; !slices.Equal(f.sound.played, want) {
		t.Errorf("sons %v, quero %v", f.sound.played, want)
	}
}

func TestClearSoundFollowsTheStreak(t *testing.T) {
	f := newFixture(t, options{})
	for range 2 {
		f.session.game.board[0] = [Side]Color{0, 1, 1, 1, 1, 1, 1, 1}
		f.session.cursor = Point{}
		f.send(input.Enter)
	}
	if want := []sound.Effect{sound.Snap, sound.Eat(1), sound.Snap, sound.Eat(2)}; !slices.Equal(f.sound.played, want) {
		t.Errorf("sons %v, quero %v", f.sound.played, want)
	}
}

func TestDurationCountsOnlyPlayTime(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config func(config.Values)
		play   func(*fixture)
		want   int
	}{
		{"jogando", nil, func(f *fixture) { f.wait(10) }, 10},
		{"sem foco", nil, func(f *fixture) { f.wait(10); f.send(input.FocusOut); f.wait(60); f.send(input.FocusIn); f.wait(5) }, 15},
		{"sem foco, com a pausa desligada", func(cfg config.Values) { cfg[config.PauseOnFocusOutKey] = false },
			func(f *fixture) { f.send(input.FocusOut); f.wait(60) }, 60},
		{"ajuda", nil, func(f *fixture) { f.send(input.Help); f.wait(60); f.send(input.Help); f.wait(5) }, 5},
		{"pergunta de saída", nil, func(f *fixture) { f.wait(5); f.send(input.Quit); f.wait(60) }, 5},
		{"terminal pequeno", nil, func(f *fixture) { f.wait(5); f.resize(20, 5); f.wait(60); f.resize(80, 24); f.wait(5) }, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, options{config: tc.config})
			f.send(input.Enter)
			tc.play(f)
			f.send(input.Interrupt)
			if got := f.saved()[0].DurationS; got != tc.want {
				t.Errorf("%d segundos, quero %d", got, tc.want)
			}
		})
	}
}

func TestResizeKeepsTheGame(t *testing.T) {
	f := newFixture(t, options{})
	f.send(input.Enter)
	f.resize(27, 10)
	if !strings.Contains(f.screenText(), "Precisa 48x11") {
		t.Errorf("faltou o aviso de terminal pequeno:\n%s", f.screenText())
	}
	f.send(input.Right, input.Enter)
	if f.session.game.Pieces() != 1 {
		t.Error("jogou às cegas, sem o tabuleiro na tela")
	}
	f.resize(28, 17)
	if text := f.screenText(); !strings.Contains(text, "██") || !strings.Contains(text, "Pontos 1") {
		t.Errorf("a partida deveria voltar no layout estreito:\n%s", text)
	}
}

func TestWithoutStore(t *testing.T) {
	f := newFixture(t, options{noStore: true})
	if !strings.Contains(f.screenText(), "Recorde —") {
		t.Error("sem banco não há recorde a mostrar")
	}
	f.losing()
	f.send(input.Enter)
	if f.session.over == nil || f.session.over.NewBest || len(f.warnings) > 0 {
		t.Errorf("fim %+v, avisos %v", f.session.over, f.warnings)
	}
}

func TestStoreFailureWarnsAndIsNotARecord(t *testing.T) {
	f := newFixture(t, options{})
	_ = f.store.Close()
	f.losing()
	f.send(input.Enter)
	if f.session.over.NewBest || len(f.warnings) != 1 {
		t.Errorf("gravação falhou: recorde %v, avisos %v", f.session.over.NewBest, f.warnings)
	}
	f.send(input.Restart)
	if f.session.best.Err == nil || len(f.warnings) != 2 {
		t.Errorf("leitura falhou: incerto %v, avisos %v", f.session.best.Err, f.warnings)
	}
}
