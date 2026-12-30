package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hatus/go-libs/tui/screentest"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/score"
)

// result é o que um comando devolveu.
type result struct {
	out, err string
	code     int
}

// rig é uma instalação temporária: banco e config em pastas do teste, sem tty.
type rig struct {
	t   *testing.T
	dir string
	app *app
	out *bytes.Buffer
	err *bytes.Buffer
	// terms recebe o terminal simulado de cada tela que o app abre
	terms chan vt.MockTerm
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GAMES_CLI_DB", filepath.Join(dir, "scores.db"))
	t.Setenv("GAMES_CLI_SOUNDS", filepath.Join(dir, "sounds")) // vazio: nada toca
	t.Setenv("GAMES_CLI_CONF", filepath.Join(dir, "conf"))
	testRig := &rig{t: t, dir: dir, out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	testRig.app = &app{
		ctx:        context.Background(),
		signalCode: func() int { return 143 },
		stdout:     testRig.out, stderr: testRig.err,
		games: newRegistry(builtinGames()...),
		isTTY: func() bool { return false },
	}
	return testRig
}

// withTerminal dá ao rig um terminal simulado de 80x24.
func (r *rig) withTerminal() {
	r.t.Helper()
	r.app.isTTY = func() bool { return true }
	r.terms = make(chan vt.MockTerm, 4)
	r.app.openScreen = func() (tcell.Screen, error) {
		term := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})
		screen, err := tcell.NewTerminfoScreenFromTty(term, screenOptions...)
		if err != nil {
			return nil, err
		}
		if err := start(screen); err != nil {
			return nil, err
		}
		r.terms <- term // só depois do Init: o emulador não aceita teclas antes
		return screen, nil
	}
}

func (r *rig) run(args ...string) result {
	r.t.Helper()
	r.out.Reset()
	r.err.Reset()
	code := r.app.run(args)
	return result{r.out.String(), r.err.String(), code}
}

func expect(t *testing.T, got result, code int) {
	t.Helper()
	if got.code != code {
		t.Errorf("saiu com %d, esperava %d (stdout %q, stderr %q)", got.code, code, got.out, got.err)
	}
}

func contains(t *testing.T, text, want, what string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%s: não achei %q em %q", what, want, text)
	}
}

func TestList(t *testing.T) {
	got := newRig(t).run("list")
	expect(t, got, 0)
	if !regexp.MustCompile(`(?m)^snake\tcobrinha`).MatchString(got.out) {
		t.Errorf("list deveria ser nome<TAB>descrição: %q", got.out)
	}
	contains(t, got.out, "typer\tteste de digitação", "o typer na lista")
	contains(t, got.out, "blocks\tencaixe as peças", "o blocks na lista")
	expect(t, newRig(t).run("list", "x"), 2)
}

func TestSize(t *testing.T) {
	cases := []struct{ name, cols, rows, want string }{
		// 200x40: tabuleiro 18x36 (2*18+2 colunas) mais o painel (30)
		{"com painel", "200", "40", "68 40\n"},
		{"sem espaço para o painel, a largura toda", "50", "40", "50 40\n"},
		{"pequeno demais para o tabuleiro, o que recebeu", "10", "5", "10 5\n"},
	}
	typer := newRig(t).run("size", "typer", "80", "24")
	if expect(t, typer, 0); typer.out != "80 24\n" {
		t.Errorf("o typer usa o terminal todo: %q", typer.out)
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := newRig(t).run("size", "snake", testCase.cols, testCase.rows)
			expect(t, got, 0)
			if got.out != testCase.want {
				t.Errorf("size: %q, quero %q", got.out, testCase.want)
			}
		})
	}
	for _, args := range [][]string{
		{"size"}, {"size", "snake", "80"}, {"size", "nada", "80", "24"},
		{"size", "snake", "x", "24"}, {"size", "snake", "80", "0"},
	} {
		got := newRig(t).run(args...)
		expect(t, got, 2)
		if got.out != "" {
			t.Errorf("%v: nada no stdout, veio %q", args, got.out)
		}
	}
}

func TestSizeBlocks(t *testing.T) {
	for _, testCase := range []struct{ name, cols, rows, want string }{
		{"largo", "80", "24", "64 19\n"},
		{"estreito", "40", "30", "34 25\n"},
		{"no máximo 4x", "300", "100", "96 35\n"},
		{"não cabe: o que precisa", "20", "5", "48 11\n"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			got := newRig(t).run("size", "blocks", testCase.cols, testCase.rows)
			if expect(t, got, 0); got.out != testCase.want {
				t.Errorf("size: %q, quero %q", got.out, testCase.want)
			}
		})
	}
}

func TestSizeFixedBoardBiggerThanTerminal(t *testing.T) {
	testRig := newRig(t)
	conf := filepath.Join(testRig.dir, "conf")
	if err := os.MkdirAll(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "snake.yaml"), []byte("board: 100x50\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := testRig.run("size", "snake", "80", "24")
	expect(t, got, 0)
	if got.out != "202 54\n" {
		t.Errorf("size com tabuleiro fixo: %q", got.out)
	}
}

func TestSizeGameWithoutSize(t *testing.T) {
	testRig := newRig(t)
	testRig.app.games = newRegistry(game.Game{Name: "cheio"})
	got := testRig.run("size", "cheio", "80", "24")
	expect(t, got, 0)
	if got.out != "80 24\n" {
		t.Errorf("jogo sem Size usa o terminal todo: %q", got.out)
	}
}

// fullDisk é um stdout redirecionado para um disco cheio.
type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

func TestWriteFailureIsAnError(t *testing.T) {
	testRig := newRig(t)
	testRig.app.stdout = fullDisk{}
	got := testRig.run("list")
	expect(t, got, 1)
	if !strings.Contains(got.err, "no space left on device") {
		t.Errorf("stderr deveria dizer por que a saída falhou: %q", got.err)
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		got := newRig(t).run(arg)
		expect(t, got, 0)
		if !strings.HasPrefix(got.out, "uso: games") {
			t.Errorf("%s: ajuda %q", arg, got.out)
		}
	}
	got := newRig(t).run("--version")
	expect(t, got, 0)
	if got.out != "games "+version+"\n" {
		t.Errorf("versão: %q", got.out)
	}
	expect(t, newRig(t).run("--version", "x"), 2)
}

func TestUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"naoexiste"}, "jogo desconhecido: naoexiste"},
		{[]string{"../etc"}, "jogo desconhecido: ../etc"},
		{[]string{"--xyz"}, "opção desconhecida: --xyz"},
		{[]string{"snake", "extra"}, "uso: games <nome>"},
		{[]string{"scores", "a", "b"}, "uso: games scores [jogo]"},
		{[]string{"scores", "nada"}, "jogo desconhecido: nada"},
		{[]string{"backup", "a", "b"}, "uso: games backup [arquivo]"},
		{[]string{"backup", "-x"}, "uso: games backup [arquivo]"},
		{[]string{"restore"}, "uso: games restore <arquivo> [--merge] [--force]"},
		{[]string{"restore", "a", "b"}, "uso: games restore <arquivo> [--merge] [--force]"},
		{[]string{"restore", "a", "--xyz"}, "opção desconhecida: --xyz"},
	} {
		got := newRig(t).run(tc.args...)
		expect(t, got, 2)
		contains(t, got.err, tc.want, strings.Join(tc.args, " "))
		if got.out != "" {
			t.Errorf("%v: nada no stdout, veio %q", tc.args, got.out)
		}
	}
	got := newRig(t).run("--xyz")
	contains(t, got.err, "uso: games [comando]", "a opção desconhecida mostra a ajuda")
}

func TestPlayWithoutTerminal(t *testing.T) {
	got := newRig(t).run("snake")
	expect(t, got, 1)
	contains(t, got.err, "precisa de um terminal", "explica")
	if _, err := os.Stat(os.Getenv("GAMES_CLI_DB")); err == nil {
		t.Error("sem terminal, não deveria criar o banco")
	}
	expect(t, newRig(t).run(), 1)
}

func TestScores(t *testing.T) {
	testRig := newRig(t)
	got := testRig.run("scores")
	expect(t, got, 0)
	contains(t, got.out, "nenhuma partida registrada", "scores vazio")

	store, err := score.Open(score.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record("snake", 7, 95, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if _, err := store.Record("snake", 3, 10, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record("typer", 61, 30, map[string]any{"mode": "pt tempo 30s", "acc": 96, "raw": 66, "words_ok": 29, "words_wrong": 2}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	contains(t, testRig.run("scores", "typer").out, "0m30s  pt tempo 30s  96%  bruto 66  29/31 palavras\n", "o meta no fim da linha")
	got = testRig.run("scores", "snake")
	expect(t, got, 0)
	if !regexp.MustCompile(`^snake\n {2} 1\. {6}7  \S+ \S+  1m35s\n {2} 2\. {6}3 `).MatchString(got.out) {
		t.Errorf("top mal formatado:\n%s", got.out)
	}
	all := testRig.run("scores")
	if !strings.HasPrefix(all.out, got.out) {
		t.Errorf("scores sem jogo deveria listar os jogos com partidas:\n%s", all.out)
	}
}

func TestBackupAndRestore(t *testing.T) {
	testRig := newRig(t)
	file := filepath.Join(testRig.dir, "b.tar.gz")
	got := testRig.run("backup", file)
	expect(t, got, 0)
	if !regexp.MustCompile(`(?m)^backup: .*b\.tar\.gz$`).MatchString(got.out) {
		t.Errorf("backup deveria informar o arquivo: %q", got.out)
	}
	got = testRig.run("restore", file, "--merge")
	expect(t, got, 0)
	contains(t, got.out, "juntadas: 0 nova", "relatório do restore")
	got = testRig.run("restore", filepath.Join(testRig.dir, "nada.tar.gz"))
	expect(t, got, 1)
	contains(t, got.err, "não existe", "explica")
}

func TestPlayShowsConfigWarningAfterScreenCloses(t *testing.T) {
	testRig := newRig(t)
	testRig.withTerminal()
	conf := os.Getenv("GAMES_CLI_CONF")
	if err := os.MkdirAll(conf, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "snake.yaml"), []byte("speed:\n  start: 999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan result)
	go func() { done <- testRig.run("snake") }()
	term := <-testRig.terms // só existe depois de openScreen
	term.SendRaw([]byte("q"))
	waitForText(t, term, "Sair?")
	term.SendRaw([]byte("\r"))
	select {
	case got := <-done:
		expect(t, got, 0)
		contains(t, got.err, "games: ", "o aviso da config aparece depois de fechar a tela")
		contains(t, got.err, "speed.start", "o aviso é da chave inválida")
	case <-time.After(5 * time.Second):
		t.Fatal("snake não voltou")
	}
}

func TestSignalEndsGameWithCode(t *testing.T) {
	testRig := newRig(t)
	testRig.withTerminal()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	testRig.app.ctx = ctx
	expect(t, testRig.run("snake"), 143)
	expect(t, testRig.run(), 143)
}

func TestMenuPlaysAGameAndComesBack(t *testing.T) {
	screentest.Env(t)
	testRig := newRig(t)
	testRig.withTerminal()
	done := make(chan result)
	go func() { done <- testRig.run() }()
	term := <-testRig.terms
	waitForText(t, term, "escolhe")
	term.SendRaw([]byte("2")) // escolhe a cobrinha
	waitForText(t, term, "Começa em")
	term.SendRaw([]byte("q"))
	waitForText(t, term, "Sair?")
	term.SendRaw([]byte("\r")) // confirma a saída da partida: volta ao menu
	waitForText(t, term, "escolhe")
	select {
	case got := <-done:
		t.Fatalf("o menu fechou junto com a partida: %+v", got)
	default:
	}
	term.SendRaw([]byte("q")) // sai do menu
	select {
	case got := <-done:
		expect(t, got, 0)
		if got.err != "" {
			t.Errorf("stderr: %q", got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("o menu não fechou")
	}
}

// Sem SIGHUP, a leitura do tty falhando no meio da partida (EOF) tem de fechar o
// menu também: o tcell entrega um único EventError e o menu esperaria para sempre.
func TestMenuClosesWhenTheTerminalIsGone(t *testing.T) {
	screentest.Env(t)
	testRig := newRig(t)
	testRig.withTerminal()
	done := make(chan result)
	go func() { done <- testRig.run() }()
	term := <-testRig.terms
	waitForText(t, term, "escolhe")
	term.SendRaw([]byte("2")) // escolhe a cobrinha
	waitForText(t, term, "Começa em")
	_ = term.Stop() // o tty some: Read e Write passam a falhar
	select {
	case got := <-done:
		expect(t, got, 0)
	case <-time.After(5 * time.Second):
		t.Fatal("o menu ficou esperando um terminal que sumiu")
	}
}

func TestMenuShowsRecord(t *testing.T) {
	testRig := newRig(t)
	store, err := score.Open(score.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	if _, err := store.Record("snake", 42, 10, nil); err != nil {
		t.Fatal(err)
	}
	items := testRig.app.menuItems(store)
	if len(items) != 3 || !strings.HasPrefix(items[1].Detail, "recorde 42 · cobrinha") {
		t.Errorf("itens do menu: %+v", items)
	}
	if got := testRig.app.menuItems(nil); strings.Contains(got[1].Detail, "recorde") {
		t.Errorf("sem banco não há recorde: %+v", got)
	}
}

// screenText é o que o terminal simulado mostra agora.
func screenText(term vt.MockTerm, cols, rows int) string {
	_ = term.Drain()
	var text strings.Builder
	for y := range rows {
		for x := range cols {
			text.WriteString(string(term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)}).C))
		}
		text.WriteString("\n")
	}
	return text.String()
}

// waitForText espera o texto aparecer na tela.
func waitForText(t *testing.T, term vt.MockTerm, want string) {
	t.Helper()
	var text string
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if text = screenText(term, 80, 24); strings.Contains(text, want) {
			return
		}
	}
	t.Fatalf("não apareceu %q na tela:\n%s", want, text)
}

// Sem o foco ligado na tela, o terminal não avisa a perda de foco e a partida
// não pausa.
func TestFocusOutPausesTheGame(t *testing.T) {
	testRig := newRig(t)
	testRig.withTerminal()
	conf := os.Getenv("GAMES_CLI_CONF")
	if err := os.MkdirAll(conf, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "snake.yaml"), []byte("resume_seconds: 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan result)
	go func() { done <- testRig.run("snake") }()
	term := <-testRig.terms
	term.FocusEvent(false)
	// parada, a partida seguiria até bater na parede em menos de 1 s
	time.Sleep(1500 * time.Millisecond)
	if strings.Contains(screenText(term, 80, 24), "G A M E") {
		t.Fatal("a partida não pausou com o foco fora: a cobrinha bateu na parede")
	}
	term.SendRaw([]byte("q"))
	waitForText(t, term, "Sair?") // a confirmação, não o game over
	term.SendRaw([]byte("\r"))
	select {
	case got := <-done:
		expect(t, got, 0)
	case <-time.After(3 * time.Second):
		t.Fatal("a partida não saiu")
	}
}

// Um backup adulterado pode trazer sequências de escape no banco: nada disso
// pode chegar ao terminal.
func TestScoresStripsControlChars(t *testing.T) {
	testRig := newRig(t)
	store, err := score.Open(score.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.DB().ExecContext(context.Background(),
		"INSERT INTO scores (game, score, played_at, duration_s) VALUES (?, 1, ?, 1)",
		"snake\x1b[2J", "\x1b]0;titulo\x07\u009b31m")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	got := testRig.run("scores")
	expect(t, got, 0)
	if strings.ContainsAny(got.out, "\x1b\x07\u009b") {
		t.Errorf("saída com caracteres de controle: %q", got.out)
	}
}

// O nome de uma entrada do .tar.gz vai na mensagem de recusa: um arquivo
// adulterado não pode mandar escape ao terminal por ali.
func TestRestoreStripsControlChars(t *testing.T) {
	testRig := newRig(t)
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	header := &tar.Header{Name: "x\x1b]0;titulo\x07\u009b31m", Typeflag: tar.TypeReg, Mode: 0o644}
	if err := writer.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(writer.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(testRig.dir, "ruim.tar.gz")
	if err := os.WriteFile(file, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	got := testRig.run("restore", file)
	expect(t, got, 1)
	contains(t, got.err, "entrada inesperada", "recusa")
	if strings.ContainsAny(got.err, "\x1b\x07\u009b") {
		t.Errorf("erro com caracteres de controle: %q", got.err)
	}
}

// Os caminhos vêm de quem roda (argumento, variável de ambiente): o relatório do
// backup e do restore não pode mandar escape ao terminal por eles.
func TestBackupAndRestoreStripControlCharsFromPaths(t *testing.T) {
	testRig := newRig(t)
	hostile := filepath.Join(testRig.dir, "ação\x1b]0;x\x07\u009b31m")
	if err := os.MkdirAll(hostile, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GAMES_CLI_DB", filepath.Join(hostile, "scores.db"))
	store, err := score.Open(score.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	_, recordErr := store.Record("snake", 7, 95, nil)
	if err := errors.Join(recordErr, store.Close()); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(hostile, "b.tar.gz")
	backup := testRig.run("backup", file)
	expect(t, backup, 0)
	restore := testRig.run("restore", file)
	expect(t, restore, 0)
	for _, out := range []string{backup.out, restore.out} {
		if strings.ContainsAny(out, "\x1b\x07\u009b") {
			t.Errorf("saída com caracteres de controle: %q", out)
		}
		contains(t, out, "ação", "o nome acentuado fica intacto")
	}
}

// A tela descarta os caracteres de controle do texto que os jogos desenham.
func TestScreenDropsControlChars(t *testing.T) {
	screentest.Env(t)
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}), screenOptions...)
	if err != nil {
		t.Fatal(err)
	}
	if err := start(screen); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.PutStr(0, 0, "\x1bá")
	if got, _, _ := screen.Get(0, 0); got != "á" {
		t.Errorf("célula = %q, esperava %q", got, "á")
	}
}
