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
	warnings []string
	now      time.Time
}

func newFixture(t *testing.T, cols, rows int, configure ...func(config.Values)) *fixture {
	t.Helper()
	f := &fixture{t: t, now: time.Unix(1_700_000_000, 0)}
	term, screen := screentest.New(t, cols, rows)
	f.term, f.tty = term, screen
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
	f.store = store
	f.session = newSession(canvas.New(screen), game.Env{
		Config: cfg, Store: store,
		Warn: func(text string) { f.warnings = append(f.warnings, text) },
		SaveConfig: func(changes config.Values) error {
			f.saved = append(f.saved, changes)
			return f.saveErr
		},
	}, deps{now: func() time.Time { return f.now }, rand: first})
	return f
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
	for _, r := range s {
		f.session.HandleEvent(input.Event{Kind: input.Char, Rune: r})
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
	c := f.session.canvas
	cols, rows := c.Size()
	var out strings.Builder
	for y := range rows {
		for x := range cols {
			glyph, _, _ := c.At(x, y)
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
	f := newFixture(t, 80, 24)
	f.contains("idioma português   modo tempo   duração 30s")
	f.send(input.Up)
	f.contains("duração 60s")
	f.send(input.Left, input.Down)
	f.contains("modo palavras   total 25")
	f.send(input.Left, input.Up)
	f.contains("idioma inglês")
	f.send(input.Right, input.Right, input.Down)
	f.contains("total 10")

	f.write("x")
	f.send(input.Up, input.Left)
	check(t, f.session.choice.words, 10, "digitando, as setas não mudam nada")
	check(t, f.session.option, 2, "opção")
}

func TestCustomValueSteps(t *testing.T) {
	custom := func(cfg config.Values) { cfg["time"] = 45 }
	f := newFixture(t, 80, 24, custom)
	f.contains("duração 45s")
	f.send(input.Up)
	check(t, f.session.choice.seconds, 60, "preset seguinte")
	f = newFixture(t, 80, 24, custom)
	f.send(input.Down)
	check(t, f.session.choice.seconds, 30, "preset anterior")
}

func TestTimeTest(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.write(" ")
	check(t, f.session.state, idle, "espaço não começa")
	check(t, f.session.Timeout(), time.Hour, "parado")
	f.answer(1)
	check(t, f.session.state, typing, "a primeira letra começa")
	f.answer(5)
	f.contains("30s · ")
	f.now = f.now.Add(30 * time.Second)
	check(t, f.session.Timeout(), 0, "no prazo")
	words := f.session.test.current
	f.write("x") // chegou depois do tempo
	check(t, f.session.state, done, "acabou")
	check(t, len(f.session.test.words[words].typed), 0, "a tecla fora do prazo não conta")
	f.contains("Resultado")
	f.contains("Novo recorde!")
	f.contains("pt tempo 30s")

	best, ok := f.store.BestOf(gameName, "pt tempo 30s")
	check(t, ok, true, "gravado")
	check(t, best, f.session.result.WPM, "pontos")

	check(t, f.send(input.Enter), false, "de novo")
	check(t, f.session.state, idle, "parado")
	f.contains(fmt.Sprintf("recorde %d ppm", best))
}

func TestWordsTest(t *testing.T) {
	f := newFixture(t, 80, 24, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 10 })
	f.answer(1)
	f.now = f.now.Add(12 * time.Second)
	f.contains("1/10 · ")
	f.answer(9)
	check(t, f.session.state, done, "acabou nas 10 palavras")
	check(t, f.session.result.Mode, "pt palavras 10 em 12s", "modo")
	check(t, f.session.result.Accuracy, 100, "precisão")
	top, err := f.store.Top(gameName, 1)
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
	f := newFixture(t, 80, 24)
	f.answer(3)
	check(t, f.send(input.Esc), false, "Esc cancela, não sai")
	check(t, f.session.state, idle, "parado")
	f.answer(3)
	f.send(input.Tab)
	check(t, f.session.test.current, 0, "Tab recomeça")
	if _, ok := f.store.Best(gameName); ok {
		t.Error("teste cancelado não grava")
	}
	check(t, f.send(input.Esc), true, "Esc parado sai")
	check(t, f.send(input.Interrupt), true, "Ctrl+C sai")
}

func TestFocusOut(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.write("a")
	f.send(input.FocusOut)
	check(t, f.session.state, idle, "perder o foco cancela")
	f.contains(lostFocus)

	f = newFixture(t, 80, 24, func(cfg config.Values) { cfg["pause_on_focus_out"] = false })
	f.write("a")
	f.send(input.FocusOut)
	check(t, f.session.state, typing, "ignorado com false")
}

func TestPasteIsDiscarded(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.send(input.PasteStart)
	f.write("texto colado")
	check(t, f.send(input.Esc), false, "nada colado vale")
	check(t, f.session.state, idle, "colar não começa o teste")
	f.send(input.PasteEnd)
	f.write("a")
	check(t, f.session.state, typing, "depois de colar volta ao normal")
}

func TestSavesOnlyWhatChanged(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.session.Close()
	check(t, len(f.saved), 0, "nada mudou")
	f.send(input.Up, input.Left, input.Up)
	f.saveErr = errors.New("disco cheio")
	f.session.Close()
	check(t, fmt.Sprint(f.saved), "[map[mode:words time:60]]", "só o que mudou")
	check(t, len(f.warnings), 1, "a falha vira aviso")
}

func TestScreenSizes(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {40, 12}, {80, 24}, {200, 50}} {
		f := newFixture(t, size[0], size[1], func(cfg config.Values) { cfg["mode"] = modeWords })
		f.contains("português")
		f.contains("25")
		f.contains("Esc sai")
		f.answer(12)
		f.contains("12/25")
		f.contains("Esc cancela")
		f.now = f.now.Add(time.Minute)
		f.answer(13)
		f.contains("Resultado")
		f.contains("ppm")
		f.contains("100%")
		f.contains("Voltar")
	}
}

func TestSmallScreen(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.write("a")
	f.resize(29, 9)
	check(t, f.session.state, idle, "teste cancelado")
	check(t, f.session.notice, smallScreen, "com aviso")
	f.contains("Terminal pequeno")
	check(t, f.send(input.Left), false, "ignorado")
	f.write("q")
	check(t, f.session.HandleEvent(input.Event{Kind: input.Char, Rune: 'q'}), true, "q sai")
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
	f := newFixture(t, 80, 24)
	f.send(input.Records)
	check(t, f.session.state, records, "abre parado")
	f.contains("Nenhum teste neste modo ainda.")
	f.write("a")
	check(t, f.session.state, records, "letra não começa o teste ali")
	check(t, f.send(input.Esc), false, "Esc volta, não sai")
	check(t, f.session.state, idle, "de volta ao teste")

	f.write("a")
	f.send(input.Records)
	check(t, f.session.state, typing, "ignorado digitando")

	f.now = f.now.Add(time.Minute)
	f.session.Update()
	result := f.session.result
	f.send(input.Records, input.Esc)
	check(t, f.session.state, done, "volta ao resultado")
	check(t, f.session.result, result, "intacto")
	f.send(input.Records)
	check(t, f.send(input.Interrupt), true, "Ctrl+C sai")
}

func TestRecordsShowWhatWasPlayed(t *testing.T) {
	f := newFixture(t, 80, 24, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 10 })
	f.answer(1)
	f.now = f.now.Add(12 * time.Second)
	f.answer(9)
	wpm := f.session.result.WPM
	f.send(input.Records)
	f.contains("Recordes · pt palavras 10")
	f.contains(fmt.Sprintf("1 teste · melhor %d · média %d ppm · precisão 100%%", wpm, wpm))
	f.contains("▸  1")
	f.contains(fmt.Sprintf("bruto %d · palavras 10/10 · duração 12s", f.session.result.Raw))
	f.contains(fmt.Sprintf("certas %d · erradas 0 · a mais 0 · faltou 0", f.session.result.Correct))
	f.contains("Esc volta")
}

func TestRecordsList(t *testing.T) {
	f := newFixture(t, 30, 10)
	for wpm := 10; wpm <= 120; wpm += 10 {
		f.record(wpm)
	}
	f.send(input.Records, input.Up)
	check(t, f.session.history.cursor, 0, "para no topo")
	check(t, len(f.session.history.top), topShown, "só o top 10")
	f.contains("12 testes · melhor 120")
	f.contains("média 65 ppm · precisão 90%")
	f.contains("palavras —")
	for range 20 {
		f.send(input.Down)
	}
	check(t, f.session.history.cursor, topShown-1, "para no fim")
	f.contains("▸ 10   30")
	f.contains("   9   40") // em 30x10 cabem dois
	f.contains("Esc volta")
}

func TestRecordsScreenSizes(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {80, 24}, {200, 50}} {
		f := newFixture(t, size[0], size[1])
		f.contains("Ctrl+R recordes")
		f.record(60)
		f.record(50)
		f.send(input.Records, input.Down)
		f.contains("Recordes · pt tempo 30s")
		f.contains("▸  2   50")
		f.contains("faltou 0")
		f.contains("Esc volta")
	}
}

func TestRecordsWithoutStore(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.session.store = nil
	f.send(input.Records)
	f.contains("Recordes indisponíveis")
}

func TestResultKeepsKeysOnSmallestScreen(t *testing.T) {
	f := newFixture(t, 30, 10, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 10 })
	f.answer(1)
	f.now = f.now.Add(12 * time.Second)
	f.answer(9)
	for _, want := range []string{"ppm · 100%", "Tab/Enter", "De novo", "Ctrl+R", "Recordes", "Voltar"} {
		f.contains(want)
	}
}

func TestEscOnResultGoesBack(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.write("a")
	f.now = f.now.Add(time.Minute)
	f.session.Update()
	check(t, f.send(input.Esc), false, "no resultado volta")
	check(t, f.session.state, idle, "ao teste")
	check(t, f.send(input.Esc), true, "e só ali sai")
}

func TestIdleSaysWhatToDo(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {80, 24}} {
		f := newFixture(t, size[0], size[1])
		f.contains("digite para começar")
		f.contains("←→")
		f.contains("↑↓")
		f.write("a")
		if strings.Contains(f.screen(), "digite para começar") {
			t.Errorf("%v: digitando não precisa do convite", size)
		}
	}
}

func TestNarrowOptionsStayApart(t *testing.T) {
	f := newFixture(t, needCols, needRows, func(cfg config.Values) { cfg["mode"], cfg["words"] = modeWords, 500 })
	f.contains("português   palavras   500")
}

func TestRecordsSelectsLastTest(t *testing.T) {
	f := newFixture(t, 80, 24)
	f.record(900)
	f.record(800)
	f.answer(5)
	f.now = f.now.Add(time.Minute)
	f.session.Update()
	f.send(input.Records)
	check(t, f.session.history.cursor, 2, "o teste que acabou de ser feito")
	f.contains("#  ppm  prec  data")
}
