package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hatus/games-cli/internal/score"
)

var ctx = context.Background()

// env é uma instalação temporária: banco e diretório de config.
type env struct {
	t             *testing.T
	dir, db, conf string
}

func newEnv(t *testing.T) env {
	dir := t.TempDir()
	testEnv := env{t: t, dir: dir, db: filepath.Join(dir, "data", "scores.db"), conf: filepath.Join(dir, "conf")}
	if err := os.Mkdir(testEnv.conf, 0o700); err != nil {
		t.Fatal(err)
	}
	return testEnv
}

func (e env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e env) write(path, content string) {
	e.t.Helper()
	e.must(os.WriteFile(path, []byte(content), 0o600))
}

func (e env) read(path string) string {
	e.t.Helper()
	data, err := os.ReadFile(path)
	e.must(err)
	return string(data)
}

func (e env) yaml(name string) string { return filepath.Join(e.conf, name) }

func (e env) add(points ...int) {
	e.t.Helper()
	s, err := score.Open(e.db)
	e.must(err)
	defer func() { e.must(s.Close()) }()
	for _, p := range points {
		_, err := s.Record("snake", p, 10, nil)
		e.must(err)
	}
}

// scores são os pontos gravados em path, do maior para o menor.
func (e env) scores(path string) []int {
	e.t.Helper()
	s, err := score.Open(path)
	e.must(err)
	defer func() { e.must(s.Close()) }()
	entries, err := s.Top("snake", 100)
	e.must(err)
	var points []int
	for _, entry := range entries {
		points = append(points, entry.Score)
	}
	return points
}

func (e env) wantScores(what string, want ...int) {
	e.t.Helper()
	if got := e.scores(e.db); !slices.Equal(got, want) {
		e.t.Errorf("%s: %v, esperava %v", what, got, want)
	}
}

func (e env) glob(pattern string) []string {
	e.t.Helper()
	found, err := filepath.Glob(pattern)
	e.must(err)
	return found
}

func (e env) create(name string) string {
	e.t.Helper()
	file, err := Create(ctx, Options{Conf: e.conf, DB: e.db, File: filepath.Join(e.dir, name)})
	e.must(err)
	return file
}

func (e env) options(file string) Options { return Options{Conf: e.conf, DB: e.db, File: file} }

func (e env) restore(o Options) string {
	e.t.Helper()
	report, err := Restore(ctx, o)
	e.must(err)
	return strings.Join(report, "\n")
}

func contains(t *testing.T, text, part, what string) {
	t.Helper()
	if !strings.Contains(text, part) {
		t.Errorf("%s: %q não contém %q", what, text, part)
	}
}

// names são as entradas do arquivo, na ordem.
func (e env) names(file string) []string {
	e.t.Helper()
	opened, err := os.Open(file)
	e.must(err)
	defer func() { _ = opened.Close() }()
	gz, err := gzip.NewReader(opened)
	e.must(err)
	var names []string
	for tr := tar.NewReader(gz); ; {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return names
		}
		e.must(err)
		names = append(names, header.Name)
	}
}

// standard é a instalação com duas partidas, duas configs e um backup delas.
func standard(t *testing.T) (env, string) {
	testEnv := newEnv(t)
	testEnv.add(10, 20)
	testEnv.write(testEnv.yaml("games.yaml"), "resume_seconds: 1\n")
	testEnv.write(testEnv.yaml("snake.yaml"), "board: 20x10\n")
	testEnv.write(testEnv.yaml("snake.yaml.example"), "não vai\n")
	return testEnv, testEnv.create("b1.tar.gz")
}

func TestCreate(t *testing.T) {
	testEnv, file := standard(t)
	want := []string{"manifest.json", "scores.db", "conf/", "conf/games.yaml", "conf/snake.yaml"}
	if got := testEnv.names(file); !slices.Equal(got, want) {
		t.Errorf("entradas: %v, esperava %v", got, want)
	}
	if _, err := Create(ctx, testEnv.options(file)); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Errorf("não sobrescreve um backup: %v", err)
	}
	t.Chdir(testEnv.dir)
	name, err := Create(ctx, Options{Conf: testEnv.conf, DB: testEnv.db})
	testEnv.must(err)
	if ok, _ := filepath.Match("games-cli-backup-????????-??????.tar.gz", name); !ok {
		t.Errorf("nome padrão: %q", name)
	}
}

func TestCreateInterrupted(t *testing.T) {
	testEnv, _ := standard(t)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Create(canceled, testEnv.options(filepath.Join(testEnv.dir, "b2.tar.gz"))); !errors.Is(err, errInterrupted) {
		t.Errorf("backup cancelado: %v", err)
	}
	if left := testEnv.glob(filepath.Join(testEnv.dir, "b2*")); len(left) != 0 {
		t.Errorf("sobrou: %v", left)
	}
}

func TestRestoreReplacesAndForce(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.add(30)
	testEnv.write(testEnv.yaml("snake.yaml"), "board: auto\n")
	testEnv.must(os.Remove(testEnv.yaml("games.yaml")))

	report := testEnv.restore(testEnv.options(file))
	testEnv.wantScores("volta ao banco do backup", 20, 10)
	baks := testEnv.glob(testEnv.db + ".bak-*")
	if len(baks) != 1 || !slices.Equal(testEnv.scores(baks[0]), []int{30, 20, 10}) {
		t.Errorf(".bak deveria ter o banco anterior: %v", baks)
	}
	if got := testEnv.read(testEnv.yaml("games.yaml")); got != "resume_seconds: 1\n" {
		t.Errorf("yaml ausente é restaurado: %q", got)
	}
	if got := testEnv.read(testEnv.yaml("snake.yaml")); got != "board: auto\n" {
		t.Errorf("yaml existente fica sem Force: %q", got)
	}
	contains(t, report, "conf/snake.yaml mantido", "relatório")

	force := testEnv.options(file)
	force.Force = true
	contains(t, testEnv.restore(force), "conf/snake.yaml restaurado (anterior em conf/snake.yaml.bak-", "relatório")
	if got := testEnv.read(testEnv.yaml("snake.yaml")); got != "board: 20x10\n" {
		t.Errorf("Force sobrescreve: %q", got)
	}
	ybaks := testEnv.glob(testEnv.yaml("snake.yaml.bak-*"))
	if len(ybaks) != 1 || testEnv.read(ybaks[0]) != "board: auto\n" {
		t.Errorf(".bak do yaml: %v", ybaks)
	}
}

// Uma partida gravada depois da cópia do banco atual, antes da troca, vai para
// o .bak: não some dos dois bancos.
func TestRestoreKeepsScoreRecordedAfterBak(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.add(30)
	o := testEnv.options(file)
	o.onNoReturn = func() { testEnv.add(99) }
	testEnv.restore(o)
	testEnv.wantScores("volta ao banco do backup", 20, 10)
	baks := testEnv.glob(testEnv.db + ".bak-*")
	if len(baks) != 1 || !slices.Equal(testEnv.scores(baks[0]), []int{99, 30, 20, 10}) {
		t.Errorf(".bak deveria ter a partida gravada durante o restore: %v", baks)
	}
}

// Com Force, um symlink quebrado no lugar do yaml é trocado pelo arquivo do
// backup, sem .bak: não há conteúdo para guardar.
func TestRestoreForceOverBrokenSymlink(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.must(os.Remove(testEnv.yaml("games.yaml")))
	testEnv.must(os.Symlink(filepath.Join(testEnv.dir, "nao-existe.yaml"), testEnv.yaml("games.yaml")))
	o := testEnv.options(file)
	o.Force = true
	report := testEnv.restore(o)
	contains(t, report, "conf/games.yaml restaurado\n", "relatório")
	info, err := os.Lstat(testEnv.yaml("games.yaml"))
	testEnv.must(err)
	if !info.Mode().IsRegular() || testEnv.read(testEnv.yaml("games.yaml")) != "resume_seconds: 1\n" {
		t.Errorf("games.yaml deveria ser o arquivo do backup: %v", info.Mode())
	}
	if left := testEnv.glob(testEnv.yaml("games.yaml.bak-*")); len(left) != 0 {
		t.Errorf("symlink quebrado não tem .bak: %v", left)
	}
}

// Quem já está com o banco aberto continua gravando no banco restaurado.
func TestRestoreKeepsOpenConnections(t *testing.T) {
	testEnv, file := standard(t)
	playing, err := score.Open(testEnv.db)
	testEnv.must(err)
	defer func() { _ = playing.Close() }()
	testEnv.add(30)

	testEnv.restore(testEnv.options(file))
	_, err = playing.Record("snake", 99, 1, nil)
	testEnv.must(err)
	testEnv.wantScores("partida aberta durante o restore", 99, 20, 10)
}

// Um jogo que cria o banco durante um restore sem banco grava no banco
// restaurado, e não num arquivo que um rename trocaria.
func TestRestoreWithoutDatabaseKeepsNewConnections(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.must(os.Remove(testEnv.db))
	var playing *score.Store
	o := testEnv.options(file)
	o.onNoReturn = func() {
		var err error
		playing, err = score.Open(testEnv.db)
		testEnv.must(err)
	}
	testEnv.restore(o)
	defer func() { _ = playing.Close() }()
	_, err := playing.Record("snake", 99, 1, nil)
	testEnv.must(err)
	testEnv.wantScores("jogo que criou o banco durante o restore", 99, 20, 10)
}

// Sem banco não há .bak: se um jogo grava no banco criado pelo restore, o
// restore para sem apagar a partida, e rodar de novo a guarda no .bak.
func TestRestoreWithoutDatabaseKeepsScoreOfNewConnection(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.must(os.Remove(testEnv.db))
	o := testEnv.options(file)
	o.onNoReturn = func() { testEnv.add(99) }
	if _, err := Restore(ctx, o); err == nil || !strings.Contains(err.Error(), "rode o restore de novo") {
		t.Fatalf("esperava falha pela partida gravada durante o restore: %v", err)
	}
	testEnv.wantScores("banco sem mudança", 99)

	testEnv.restore(testEnv.options(file))
	testEnv.wantScores("segunda tentativa restaura", 20, 10)
	baks := testEnv.glob(testEnv.db + ".bak-*")
	if len(baks) != 1 || !slices.Equal(testEnv.scores(baks[0]), []int{99}) {
		t.Errorf(".bak deveria ter a partida do jogo: %v", baks)
	}
}

func TestRestoreWithoutCurrentDatabase(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.must(os.RemoveAll(filepath.Dir(testEnv.db)))
	report := testEnv.restore(testEnv.options(file))
	testEnv.wantScores("banco criado do zero", 20, 10)
	if strings.Contains(report, "salvo em") {
		t.Errorf("não há o que salvar: %s", report)
	}
}

func TestRestoreOverUnreadableDatabase(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.write(testEnv.db, strings.Repeat("lixo ", 200))
	report := testEnv.restore(testEnv.options(file))
	testEnv.wantScores("troca o arquivo inteiro", 20, 10)
	baks := testEnv.glob(testEnv.db + ".bak-*")
	if len(baks) != 1 || !strings.HasPrefix(testEnv.read(baks[0]), "lixo ") {
		t.Errorf("o banco ilegível é guardado como está: %v", baks)
	}
	contains(t, report, "banco atual salvo em "+baks[0], "relatório")
}

// Um banco de versão mais nova que a do games-cli não abre, e o restore o guarda
// e o troca, como faz com o ilegível.
func TestRestoreOverNewerVersionDatabase(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.write(testEnv.db, string(testEnv.databaseBytes("PRAGMA user_version = 9")))
	testEnv.restore(testEnv.options(file))
	testEnv.wantScores("troca o arquivo inteiro", 20, 10)
	if baks := testEnv.glob(testEnv.db + ".bak-*"); len(baks) != 1 {
		t.Errorf("o banco de versão mais nova é guardado: %v", baks)
	}
}

// Um banco que não abre por motivo que nada diz sobre o conteúdo (travado, sem
// permissão, disco) não é trocado: o restore recusa, sem .bak.
func TestRestoreKeepsDatabaseThatFailsToOpen(t *testing.T) {
	testEnv, file := standard(t)
	before := testEnv.read(testEnv.db)
	o := testEnv.options(file)
	o.open = func(string) (*score.Store, error) { return nil, errors.New("database is locked") }
	if _, err := Restore(ctx, o); err == nil || !strings.Contains(err.Error(), "database is locked") {
		t.Fatalf("esperava recusar o restore: %v", err)
	}
	if testEnv.read(testEnv.db) != before {
		t.Error("o banco atual foi trocado")
	}
	if baks := testEnv.glob(testEnv.db + ".bak-*"); len(baks) != 0 {
		t.Errorf("não devia haver .bak: %v", baks)
	}
}

// Já um banco cujo conteúdo não serve é guardado e trocado.
func TestRestoreReplacesDatabaseWithUnusableContent(t *testing.T) {
	testEnv, file := standard(t)
	o := testEnv.options(file)
	o.open = func(string) (*score.Store, error) { return nil, &score.VersionError{Found: 9} }
	testEnv.restore(o)
	testEnv.wantScores("troca o arquivo inteiro", 20, 10)
	if baks := testEnv.glob(testEnv.db + ".bak-*"); len(baks) != 1 {
		t.Errorf("o banco antigo é guardado: %v", baks)
	}
}

// Uma cópia que falha no meio não pode sobrar com cara de cópia válida.
func TestFailedRawCopyLeavesNoBak(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.write(testEnv.db, strings.Repeat("lixo ", 200))
	testEnv.must(os.Mkdir(testEnv.db+"-wal", 0o700)) // a cópia do -wal falha: é um diretório
	if _, err := Restore(ctx, testEnv.options(file)); err == nil {
		t.Fatal("esperava a falha da cópia")
	}
	if left := testEnv.glob(testEnv.db + ".bak-*"); len(left) != 0 {
		t.Errorf("sobrou: %v", left)
	}
	if !strings.HasPrefix(testEnv.read(testEnv.db), "lixo ") {
		t.Error("o banco original não podia ser tocado")
	}
}

// Um banco que o Open recusa, com outra conexão aberta, ainda tem partidas no
// -wal: a cópia guardada precisa levá-las.
func TestSavedCopyKeepsWAL(t *testing.T) {
	testEnv, file := standard(t)
	newer, err := score.Open(testEnv.db)
	testEnv.must(err)
	defer func() { _ = newer.Close() }()
	testEnv.add(30)
	_, err = newer.DB().Exec("PRAGMA user_version = 7")
	testEnv.must(err)

	report := testEnv.restore(testEnv.options(file))
	_, bak, _ := strings.Cut(strings.Split(report, "\n")[0], "banco atual salvo em ")
	db, err := score.OpenDB(bak)
	testEnv.must(err)
	defer func() { testEnv.must(db.Close()) }()
	var rows, version int
	testEnv.must(db.QueryRow("SELECT COUNT(*) FROM scores").Scan(&rows))
	testEnv.must(db.QueryRow("PRAGMA user_version").Scan(&version))
	if rows != 3 || version != 7 {
		t.Errorf("cópia guardada: %d partidas, versão %d; esperava 3 e 7", rows, version)
	}
}

// A falha no yaml vem depois de o banco mudar: o erro leva o relatório junto.
func TestRestoreYAMLFailure(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignora a permissão do diretório")
	}
	testEnv, file := standard(t)
	testEnv.must(os.Chmod(testEnv.conf, 0o500))
	defer func() { testEnv.must(os.Chmod(testEnv.conf, 0o700)) }()
	o := testEnv.options(file)
	o.Force = true
	_, err := Restore(ctx, o)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("esperava falha de permissão: %v", err)
	}
	contains(t, err.Error(), "banco restaurado em "+testEnv.db, "erro")
	contains(t, err.Error(), "banco atual salvo em "+testEnv.db+".bak-", "erro")
}

// Uma falha depois do passo que não se desfaz deixa o .bak: o erro diz onde.
func TestFailureAfterNoReturnReportsBak(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignora a permissão do diretório")
	}
	testEnv, file := standard(t)
	testEnv.write(testEnv.db, strings.Repeat("lixo ", 200))
	dir := filepath.Dir(testEnv.db)
	defer func() { testEnv.must(os.Chmod(dir, 0o700)) }()
	o := testEnv.options(file)
	o.onNoReturn = func() { testEnv.must(os.Chmod(dir, 0o500)) } // o rename falha
	_, err := Restore(ctx, o)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("esperava falha de permissão: %v", err)
	}
	contains(t, err.Error(), "banco atual salvo em "+testEnv.db+".bak-", "erro")
}

func TestMerge(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.add(5)
	merge := testEnv.options(file)
	merge.Merge = true
	contains(t, testEnv.restore(merge), "partidas juntadas: 0 nova(s)", "nada novo")
	testEnv.wantScores("sem duplicar o que já existia", 20, 10, 5)

	merge.File = testEnv.create("b2.tar.gz")
	testEnv.restore(testEnv.options(file))
	testEnv.wantScores("voltou ao primeiro backup", 20, 10)
	contains(t, testEnv.restore(merge), "partidas juntadas: 1 nova(s)", "uma nova")
	testEnv.wantScores("traz a partida que faltava", 20, 10, 5)
}

// Sem banco, o --merge cria um e não guarda .bak de um banco que não existia.
func TestMergeWithoutDB(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.must(os.Remove(testEnv.db))
	merge := testEnv.options(file)
	merge.Merge = true
	report := testEnv.restore(merge)
	contains(t, report, "partidas juntadas: 2 nova(s)", "relatório")
	if strings.Contains(report, "banco atual salvo") {
		t.Errorf("relatório cita um .bak: %q", report)
	}
	if left := testEnv.glob(testEnv.db + ".bak-*"); len(left) != 0 {
		t.Errorf("sobrou: %v", left)
	}
	testEnv.wantScores("partidas do backup", 20, 10)
}

// Cancelar depois de começar a mexer no banco não interrompe o restore.
func TestCancelAfterPointOfNoReturn(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		merge bool
		setup func(env)
		want  []int
	}{
		{"troca no mesmo arquivo", false, func(env) {}, []int{20, 10}},
		{"junção", true, func(env) {}, []int{30, 20, 10}},
		{"troca do arquivo", false, func(testEnv env) { testEnv.write(testEnv.db, strings.Repeat("lixo ", 200)) }, []int{20, 10}},
		{"sem banco", false, func(testEnv env) { testEnv.must(os.Remove(testEnv.db)) }, []int{20, 10}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			testEnv, file := standard(t)
			testEnv.add(30)
			testCase.setup(testEnv)
			testEnv.must(os.Remove(testEnv.yaml("games.yaml")))
			canceled, cancel := context.WithCancel(ctx)
			o := testEnv.options(file)
			o.Merge, o.onNoReturn = testCase.merge, cancel
			report, err := Restore(canceled, o)
			testEnv.must(err)
			contains(t, strings.Join(report, "\n"), "conf/games.yaml restaurado", "relatório completo")
			testEnv.wantScores("banco", testCase.want...)
		})
	}
}

func TestCancelBeforePointOfNoReturn(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.add(30)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Restore(canceled, testEnv.options(file)); !errors.Is(err, errInterrupted) {
		t.Errorf("restore cancelado: %v", err)
	}
	testEnv.wantScores("banco intacto", 30, 20, 10)
}

// Um VACUUM INTO interrompido deixaria um .bak vazio ao lado do banco.
func TestSaveCurrentInterruptedLeavesNoBak(t *testing.T) {
	testEnv, _ := standard(t)
	store, err := score.Open(testEnv.db)
	testEnv.must(err)
	defer func() { _ = store.Close() }()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := saveCurrent(canceled, store.DB(), testEnv.db, "ts"); !errors.Is(err, errInterrupted) {
		t.Errorf("cópia cancelada: %v", err)
	}
	if left := testEnv.glob(testEnv.db + ".bak-*"); len(left) != 0 {
		t.Errorf("sobrou: %v", left)
	}
}

// Parar antes do passo que não se desfaz deixa o banco como estava: a cópia em
// .bak não serve para nada e não fica para trás.
func TestFailureBeforeNoReturnLeavesNoBak(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		restore func(context.Context, Options, string, string) ([]string, error)
		setup   func(env)
	}{
		{"junção", mergeDB, func(env) {}},
		{"troca no mesmo arquivo", replaceDB, func(env) {}},
		{"troca do arquivo", replaceDB, func(testEnv env) { testEnv.write(testEnv.db, strings.Repeat("lixo ", 200)) }},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			testEnv, file := standard(t)
			testCase.setup(testEnv)
			missing := filepath.Join(testEnv.dir, "nada", "scores.db") // o ATTACH e a cópia falham
			if _, err := testCase.restore(ctx, testEnv.options(file), missing, "ts"); err == nil {
				t.Fatal("esperava a falha")
			}
			if left := testEnv.glob(testEnv.db + ".bak-*"); len(left) != 0 {
				t.Errorf("sobrou: %v", left)
			}
		})
	}
}

type item struct {
	name, data string
	link       string // symlink para este alvo
}

// archive monta um .tar.gz com o manifest e o banco atual, mais os itens.
func (e env) archive(name string, items ...item) string {
	e.t.Helper()
	all := append([]item{{name: "manifest.json", data: `{"app":"games-cli","format":1}`}, {name: "scores.db", data: e.read(e.db)}}, items...)
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	for _, it := range all {
		header := &tar.Header{Name: it.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(it.data))}
		if it.link != "" {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, it.link, 0
		}
		e.must(tw.WriteHeader(header))
		_, err := io.WriteString(tw, it.data)
		e.must(err)
	}
	e.must(tw.Close())
	e.must(gz.Close())
	file := filepath.Join(e.dir, name+".tar.gz")
	e.write(file, buffer.String())
	return file
}

func (e env) databaseBytes(statements ...string) string {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), "outro.db")
	db, err := sql.Open("sqlite", path)
	e.must(err)
	for _, statement := range statements {
		_, err := db.Exec(statement)
		e.must(err)
	}
	e.must(db.Close())
	return e.read(path)
}

func TestRestoreRefuses(t *testing.T) {
	testEnv, _ := standard(t)
	cases := []struct {
		name  string
		items []item
		want  string
	}{
		{"dotdot", []item{{name: "../evil.yaml", data: "x"}}, "entrada insegura '../evil.yaml'"},
		{"dotdot2", []item{{name: "conf/../../evil.yaml", data: "x"}}, "entrada insegura"},
		{"dotdot-appledouble", []item{{name: "../._evil", data: "x"}}, "entrada insegura"},
		{"absoluto", []item{{name: "/tmp/games-cli-evil.yaml", data: "x"}}, "entrada insegura"},
		{"outro", []item{{name: "conf/x.sh", data: "x"}}, "entrada inesperada 'conf/x.sh'"},
		{"conf-arquivo", []item{{name: "conf", data: "x"}}, "entrada inesperada 'conf'"},
		{"ponto-arquivo", []item{{name: ".", data: "x"}}, "entrada inesperada '.'"},
		{"symlink", []item{{name: "conf/a.yaml", link: "/etc/passwd"}}, "'conf/a.yaml' não é arquivo comum"},
		{"sem-app", []item{{name: "manifest.json", data: `{"app":"outro"}`}}, "manifest.json inválido"},
		{"formato", []item{{name: "manifest.json", data: `{"app":"games-cli","format":2}`}}, "formato mais novo (2)"},
		{"versao", []item{{name: "scores.db", data: testEnv.databaseBytes("PRAGMA user_version = 9")}}, "versão mais nova (banco 9, games-cli 1)"},
		{"versao-negativa", []item{{name: "scores.db", data: testEnv.databaseBytes("PRAGMA user_version = -1")}}, "versão do banco inválida (-1)"},
		{"corrompido", []item{{name: "scores.db", data: strings.Repeat("isto não é sqlite", 100)}}, "banco corrompido"},
	}
	for _, testCase := range cases {
		_, err := Restore(ctx, testEnv.options(testEnv.archive(testCase.name, testCase.items...)))
		if err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Errorf("%s: %v, esperava %q", testCase.name, err, testCase.want)
		}
	}
	for _, path := range []string{filepath.Join(testEnv.dir, "evil.yaml"), "/tmp/games-cli-evil.yaml", testEnv.yaml("a.yaml")} {
		if exists(path) {
			t.Errorf("escreveu fora: %s", path)
		}
	}
	testEnv.wantScores("banco intacto depois das recusas", 20, 10)

	if _, err := Restore(ctx, testEnv.options(filepath.Join(testEnv.dir, "nada.tar.gz"))); err == nil || !strings.Contains(err.Error(), "não existe") {
		t.Errorf("arquivo ausente: %v", err)
	}
}

// O gzip comprime zeros mil vezes: um backup pequeno não pode encher o disco ao
// ser descompactado, seja numa entrada gravada ou numa ignorada.
func TestExtractRefusesOversizedBackup(t *testing.T) {
	testEnv, normal := standard(t)
	const limit = 256 << 10
	zeros := strings.Repeat("\x00", 1<<20) // ~1 KB depois de comprimido
	for _, big := range []item{
		{name: "conf/grande.yaml", data: zeros},
		{name: "._grande", data: zeros}, // o tar do macOS: ignorada, mas lida
	} {
		file := testEnv.archive("grande.tar.gz", big)
		if info, err := os.Stat(file); err != nil || info.Size() > limit {
			t.Fatalf("o arquivo do teste devia ser pequeno: %v %v", info, err)
		}
		dir := t.TempDir()
		err := extract(file, dir, limit)
		if err == nil || !strings.Contains(err.Error(), "backup recusado: descompactado passa do limite de 262144 bytes") {
			t.Errorf("%s: %v", big.name, err)
		}
		// o que chegou ao disco de preparo (que o Restore descarta) cabe no limite
		if info, err := os.Stat(filepath.Join(dir, "conf", "grande.yaml")); err == nil && info.Size() > limit {
			t.Errorf("%s: gravou %d bytes", big.name, info.Size())
		}
	}
	// o que cabe no limite passa
	if err := extract(normal, t.TempDir(), limit); err != nil {
		t.Errorf("backup normal recusado: %v", err)
	}
}

// O tar termina antes do rodapé do gzip: sem ler até o fim, o CRC não é conferido.
func TestRestoreRefusesDamagedGzip(t *testing.T) {
	testEnv, file := standard(t)
	data := []byte(testEnv.read(file))
	badCRC := slices.Clone(data)
	badCRC[len(badCRC)-6] ^= 0xff // o rodapé tem 8 bytes: CRC32 e tamanho
	damages := map[string][]byte{
		"crc":        badCRC,
		"sem-rodape": data[:len(data)-8],
		"meio":       data[:len(data)/2], // corta no meio do scores.db
	}
	for name, damaged := range damages {
		bad := filepath.Join(testEnv.dir, name+".tar.gz")
		testEnv.write(bad, string(damaged))
		if _, err := Restore(ctx, testEnv.options(bad)); err == nil || !strings.Contains(err.Error(), "backup recusado") {
			t.Errorf("%s: %v, esperava a recusa", name, err)
		}
	}
	testEnv.wantScores("banco intacto", 20, 10)
}

func TestRestoreMigratesOlderBackup(t *testing.T) {
	testEnv, _ := standard(t)
	file := testEnv.archive("v0", item{name: "scores.db", data: testEnv.databaseBytes("CREATE TABLE x (y)")})
	contains(t, testEnv.restore(testEnv.options(file)), "migrado da versão 0 para 1", "relatório")
	testEnv.wantScores("banco migrado, vazio")
}

// Uma coluna nova numa migração precisa entrar em columns, senão o restore a
// perde sem erro.
func TestColumnsMatchSchema(t *testing.T) {
	store, err := score.Open(filepath.Join(t.TempDir(), "scores.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	var got string
	query := "SELECT group_concat(name, ', ') FROM pragma_table_info('scores') WHERE name <> 'id'"
	if err := store.DB().QueryRow(query).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != columns {
		t.Errorf("colunas da tabela: %q; o restore copia %q", got, columns)
	}
}

// testdata/legacy.tar.gz foi gerado no macOS por uma versão anterior do
// programa: tem entradas "._*" e repete os .yaml.
func TestRestoresLegacyBackup(t *testing.T) {
	testEnv := newEnv(t)
	names := testEnv.names("testdata/legacy.tar.gz")
	if !slices.Contains(names, "._scores.db") {
		t.Fatalf("a fixture perdeu o formato do macOS: %v", names)
	}
	report := testEnv.restore(testEnv.options("testdata/legacy.tar.gz"))
	testEnv.wantScores("partidas do backup antigo", 42, 7, 7)
	contains(t, report, "conf/games.yaml restaurado", "relatório")
	if got := testEnv.read(testEnv.yaml("snake.yaml")); got != "board: 20x10\n" {
		t.Errorf("snake.yaml: %q", got)
	}
	if got := testEnv.glob(testEnv.yaml("*")); len(got) != 2 {
		t.Errorf("arquivos de config: %v", got)
	}
}
