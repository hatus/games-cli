package typer

import (
	"errors"
	"fmt"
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
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/screentest"
)

type fixture struct {
	t        *testing.T
	term     vt.MockTerm
	tty      tcell.Screen
	session  *Session
	store    *score.Store
	saved    []config.Values
	saveErr  error
	bells    int
	warnings []string
	now      time.Time
}

func newFixture(t *testing.T, cols, rows int, configure ...func(config.Values)) *fixture {
	t.Helper()
	fixture := &fixture{t: t, now: time.Unix(1_700_000_000, 0)}
	term, screen := screentest.New(t, cols, rows)
	fixture.term, fixture.tty = term, screen
	cfg, warnings := config.Load("", gameName, Schema())
	check(t, len(warnings), 0, "avisos da config padrão")
	for _, fn := range configure {
		fn(cfg)
	}
	store, err := score.Open(filepath.Join(t.TempDir(), "scores.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	fixture.store = store
	fixture.session = newSession(canvas.New(screen), game.Env{
		Config: cfg, Store: store,
		Warn: func(text string) { fixture.warnings = append(fixture.warnings, text) },
		SaveConfig: func(changes config.Values) error {
			fixture.saved = append(fixture.saved, changes)
			return fixture.saveErr
		},
	}, deps{
		now:  func() time.Time { return fixture.now },
		rand: first,
		beep: func() { fixture.bells++ },
	})
	return fixture
}

// resize muda o tamanho da tela e avisa a sessão.
func (f *fixture) resize(cols, rows int) {
	f.t.Helper()
	f.term.SetSize(vt.Coord{X: vt.Col(cols), Y: vt.Row(rows)})
	for {
		select {
		case ev := <-f.tty.EventQ():
			if _, ok := ev.(*tcell.EventResize); ok {
				f.tty.Sync()
				f.session.Resize()
				return
			}
		case <-time.After(2 * time.Second):
			f.t.Fatal("a tela não avisou o novo tamanho")
		}
	}
}

func (f *fixture) send(kinds ...input.Kind) (quit bool) {
	for _, k := range kinds {
		quit = f.session.HandleEvent(input.Event{Kind: k})
	}
	return quit
}

func (f *fixture) write(s string) {
	for _, letter := range s {
		f.session.HandleEvent(input.Event{Kind: input.Char, Rune: letter})
	}
}

// answer digita as n próximas palavras certas.
func (f *fixture) answer(n int) {
	for range n {
		f.write(string(f.session.test.words[f.session.test.current].target) + " ")
	}
}

func (f *fixture) screen() string {
	f.session.Draw()
	target := f.session.canvas
	cols, rows := target.Size()
	var out strings.Builder
	for y := range rows {
		for x := range cols {
			glyph, _, _ := target.At(x, y)
			out.WriteString(glyph)
		}
		out.WriteString("\n")
	}
	return out.String()
}

func (f *fixture) contains(text string) {
	f.t.Helper()
	if screen := f.screen(); !strings.Contains(screen, text) {
		f.t.Errorf("a tela não tem %q:\n%s", text, screen)
	}
}

func TestOptions(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.contains("idioma português   modo tempo   duração 30s")
	fixture.send(input.Up)
	fixture.contains("duração 60s")
	fixture.send(input.Left, input.Down)
	fixture.contains("modo palavras   total 25")
	fixture.send(input.Left, input.Up)
	fixture.contains("idioma inglês")
	fixture.send(input.Right, input.Right, input.Down)
	fixture.contains("total 10")

	fixture.write("x")
	fixture.send(input.Up, input.Left)
	check(t, fixture.session.choice.words, 10, "digitando, as setas não mudam nada")
	check(t, fixture.session.option, 2, "opção")
}

func TestCustomValueSteps(t *testing.T) {
	custom := func(cfg config.Values) { cfg["time"] = 45 }
	fixture := newFixture(t, 80, 24, custom)
	fixture.contains("duração 45s")
	fixture.send(input.Up)
	check(t, fixture.session.choice.seconds, 60, "preset seguinte")
	fixture = newFixture(t, 80, 24, custom)
	fixture.send(input.Down)
	check(t, fixture.session.choice.seconds, 30, "preset anterior")
}

func TestTimeTest(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.write(" ")
	check(t, fixture.session.state, idle, "espaço não começa")
	check(t, fixture.session.Timeout(), time.Hour, "parado")
	fixture.answer(1)
	check(t, fixture.session.state, typing, "a primeira letra começa")
	fixture.answer(5)
	fixture.contains("30s · ")
	fixture.now = fixture.now.Add(30 * time.Second)
	check(t, fixture.session.Timeout(), 0, "no prazo")
	words := fixture.session.test.current
	fixture.write("x") // chegou depois do tempo
	check(t, fixture.session.state, done, "acabou")
	check(t, len(fixture.session.test.words[words].typed), 0, "a tecla fora do prazo não conta")
	fixture.contains("Resultado")
	fixture.contains("Novo recorde!")
	fixture.contains("pt tempo 30s")

	best, ok, _ := fixture.store.BestByMode(gameName, "pt tempo 30s")
	check(t, ok, true, "gravado")
	check(t, best, fixture.session.result.WPM, "pontos")

	check(t, fixture.send(input.Enter), false, "de novo")
	check(t, fixture.session.state, idle, "parado")
	fixture.contains(fmt.Sprintf("recorde %d ppm", best))
}

func TestWordsTest(t *testing.T) {
	fixture := newFixture(t, 80, 24, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 10 })
	fixture.answer(1)
	fixture.now = fixture.now.Add(12 * time.Second)
	fixture.contains("1/10 · ")
	fixture.answer(9)
	check(t, fixture.session.state, done, "acabou nas 10 palavras")
	check(t, fixture.session.result.Mode, "pt palavras 10 em 12s", "modo")
	check(t, fixture.session.result.Accuracy, 100, "precisão")
	top, err := fixture.store.Top(gameName, 1)
	if err != nil || len(top) != 1 {
		t.Fatalf("recorde não gravado: %v %v", top, err)
	}
	for _, want := range []string{
		`"mode":"pt palavras 10"`, `"acc":100`, `"words_ok":10`, `"words_wrong":0`,
		`"chars_wrong":0`, `"chars_extra":0`, `"chars_missed":0`,
	} {
		if !strings.Contains(top[0].Meta, want) {
			t.Errorf("meta sem %s: %s", want, top[0].Meta)
		}
	}
}

func TestCancel(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.answer(3)
	check(t, fixture.send(input.Esc), false, "Esc cancela, não sai")
	check(t, fixture.session.state, idle, "parado")
	fixture.answer(3)
	fixture.send(input.Tab)
	check(t, fixture.session.test.current, 0, "Tab recomeça")
	if _, ok, _ := fixture.store.Best(gameName); ok {
		t.Error("teste cancelado não grava")
	}
	check(t, fixture.send(input.Esc), true, "Esc parado sai")
	check(t, fixture.send(input.Interrupt), true, "Ctrl+C sai")
}

func TestFocusOut(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.write("a")
	fixture.send(input.FocusOut)
	check(t, fixture.session.state, idle, "perder o foco cancela")
	fixture.contains(lostFocus)

	fixture = newFixture(t, 80, 24, func(cfg config.Values) { cfg["pause_on_focus_out"] = false })
	fixture.write("a")
	fixture.send(input.FocusOut)
	check(t, fixture.session.state, typing, "ignorado com false")
}

func TestPasteIsDiscarded(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.send(input.PasteStart)
	fixture.write("texto colado")
	check(t, fixture.send(input.Esc), false, "nada colado vale")
	check(t, fixture.session.state, idle, "colar não começa o teste")
	fixture.send(input.PasteEnd)
	fixture.write("a")
	check(t, fixture.session.state, typing, "depois de colar volta ao normal")
}

func TestSavesOnlyWhatChanged(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.session.Close()
	check(t, len(fixture.saved), 0, "nada mudou")
	fixture.send(input.Up, input.Left, input.Up)
	fixture.saveErr = errors.New("disco cheio")
	fixture.session.Close()
	check(t, fmt.Sprint(fixture.saved), "[map[mode:words time:60]]", "só o que mudou")
	check(t, len(fixture.warnings), 1, "a falha vira aviso")
}

func TestScreenSizes(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {40, 12}, {80, 24}, {200, 50}} {
		fixture := newFixture(t, size[0], size[1], func(cfg config.Values) { cfg["mode"] = modeWords })
		fixture.contains("português")
		fixture.contains("25")
		fixture.contains("Esc sai")
		fixture.answer(12)
		fixture.contains("12/25")
		fixture.contains("Esc cancela")
		fixture.now = fixture.now.Add(time.Minute)
		fixture.answer(13)
		fixture.contains("Resultado")
		fixture.contains("ppm")
		fixture.contains("100%")
		fixture.contains("Voltar")
	}
}

func TestSmallScreen(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.write("a")
	fixture.resize(29, 9)
	check(t, fixture.session.state, idle, "teste cancelado")
	check(t, fixture.session.notice, smallScreen, "com aviso")
	fixture.contains("Terminal pequeno")
	check(t, fixture.send(input.Left), false, "ignorado")
	fixture.write("q")
	check(t, fixture.session.HandleEvent(input.Event{Kind: input.Char, Rune: 'q'}), true, "q sai")
}

// record grava um teste no modo padrão.
func (f *fixture) record(wpm int) {
	f.t.Helper()
	meta := map[string]any{"mode": "pt tempo 30s", "acc": 90}
	if _, err := f.store.Record(gameName, wpm, 30, meta); err != nil {
		f.t.Fatal(err)
	}
}

func TestRecordsOpensAndComesBack(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.send(input.Records)
	check(t, fixture.session.state, records, "abre parado")
	fixture.contains("Nenhum teste neste modo ainda.")
	fixture.write("a")
	check(t, fixture.session.state, records, "letra não começa o teste ali")
	check(t, fixture.send(input.Esc), false, "Esc volta, não sai")
	check(t, fixture.session.state, idle, "de volta ao teste")

	fixture.write("a")
	fixture.send(input.Records)
	check(t, fixture.session.state, typing, "ignorado digitando")

	fixture.now = fixture.now.Add(time.Minute)
	fixture.session.Update()
	result := fixture.session.result
	fixture.send(input.Records, input.Esc)
	check(t, fixture.session.state, done, "volta ao resultado")
	check(t, fixture.session.result, result, "intacto")
	fixture.send(input.Records)
	check(t, fixture.send(input.Interrupt), true, "Ctrl+C sai")
}

func TestRecordsShowWhatWasPlayed(t *testing.T) {
	fixture := newFixture(t, 80, 24, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 10 })
	fixture.answer(1)
	fixture.now = fixture.now.Add(12 * time.Second)
	fixture.answer(9)
	wpm := fixture.session.result.WPM
	fixture.send(input.Records)
	fixture.contains("Recordes · pt palavras 10")
	fixture.contains(fmt.Sprintf("1 teste · melhor %d · média %d ppm · precisão 100%%", wpm, wpm))
	fixture.contains("▸  1")
	fixture.contains(fmt.Sprintf("bruto %d · palavras 10/10 · duração 12s", fixture.session.result.Raw))
	fixture.contains(fmt.Sprintf("certas %d · erradas 0 · a mais 0 · faltou 0", fixture.session.result.Correct))
	fixture.contains("Esc volta")
}

func TestRecordsList(t *testing.T) {
	fixture := newFixture(t, 30, 10)
	for wpm := 10; wpm <= 120; wpm += 10 {
		fixture.record(wpm)
	}
	fixture.send(input.Records, input.Up)
	check(t, fixture.session.history.cursor, 0, "para no topo")
	check(t, len(fixture.session.history.top), topShown, "só o top 10")
	fixture.contains("12 testes · melhor 120")
	fixture.contains("média 65 ppm · precisão 90%")
	fixture.contains("palavras —")
	for range 20 {
		fixture.send(input.Down)
	}
	check(t, fixture.session.history.cursor, topShown-1, "para no fim")
	fixture.contains("▸ 10   30")
	fixture.contains("   9   40") // em 30x10 cabem dois
	fixture.contains("Esc volta")
}

func TestRecordsScreenSizes(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {80, 24}, {200, 50}} {
		fixture := newFixture(t, size[0], size[1])
		fixture.contains("Ctrl+R recordes")
		fixture.record(60)
		fixture.record(50)
		fixture.send(input.Records, input.Down)
		fixture.contains("Recordes · pt tempo 30s")
		fixture.contains("▸  2   50")
		fixture.contains("faltou 0")
		fixture.contains("Esc volta")
	}
}

func TestRecordsWithoutStore(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.session.store = nil
	fixture.send(input.Records)
	fixture.contains("Recordes indisponíveis")
}

func TestResultKeepsKeysOnSmallestScreen(t *testing.T) {
	fixture := newFixture(t, 30, 10, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 10 })
	fixture.answer(1)
	fixture.now = fixture.now.Add(12 * time.Second)
	fixture.answer(9)
	for _, want := range []string{"ppm · 100%", "Tab/Enter", "De novo", "Ctrl+R", "Recordes", "Voltar"} {
		fixture.contains(want)
	}
}

func TestEscOnResultGoesBack(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.write("a")
	fixture.now = fixture.now.Add(time.Minute)
	fixture.session.Update()
	check(t, fixture.send(input.Esc), false, "no resultado volta")
	check(t, fixture.session.state, idle, "ao teste")
	check(t, fixture.send(input.Esc), true, "e só ali sai")
}

func TestIdleSaysWhatToDo(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {80, 24}} {
		fixture := newFixture(t, size[0], size[1])
		fixture.contains("digite para começar")
		fixture.contains("←→")
		fixture.contains("↑↓")
		fixture.write("a")
		if strings.Contains(fixture.screen(), "digite para começar") {
			t.Errorf("%v: digitando não precisa do convite", size)
		}
	}
}

func TestNarrowOptionsStayApart(t *testing.T) {
	fixture := newFixture(t, needCols, needRows, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 500 })
	fixture.contains("português   palavras   500")
}

func TestRecordsSelectsLastTest(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	fixture.record(900)
	fixture.record(800)
	fixture.answer(5)
	fixture.now = fixture.now.Add(time.Minute)
	fixture.session.Update()
	fixture.send(input.Records)
	check(t, fixture.session.history.cursor, 2, "o teste que acabou de ser feito")
	fixture.contains("#  ppm  prec  data")
}

func TestUnreadableBestNeverClaimsRecord(t *testing.T) {
	fixture := newFixture(t, 80, 24)
	_, err := fixture.store.DB().Exec(`INSERT INTO scores (game, score, played_at, duration_s, meta)
		VALUES (?, 999, '2026-01-01T00:00:00Z', 30, 'não é json')`, gameName)
	if err != nil {
		t.Fatal(err)
	}
	fixture.session.loadBest() // o recorde não dá para ler
	check(t, len(fixture.warnings), 1, "avisos ao ler o recorde")
	fixture.send(input.Up, input.Down) // cada troca de opção relê o recorde
	check(t, len(fixture.warnings), 1, "avisos depois de trocar a opção")
	fixture.answer(6)
	fixture.now = fixture.now.Add(30 * time.Second)
	fixture.write("x")
	check(t, fixture.session.state, done, "acabou")
	if fixture.session.result.NewBest {
		t.Error("sem ler o recorde anterior, não dá para dizer que este é novo")
	}
	fixture.session.Draw()
	if strings.Contains(fixture.screen(), "Novo recorde!") {
		t.Error("a tela anuncia um recorde que ninguém conferiu")
	}
}
