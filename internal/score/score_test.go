package score

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func record(t *testing.T, s *Store, game string, points, durationS int, meta map[string]any) int64 {
	t.Helper()
	id, err := s.Record(game, points, durationS, meta)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func top(t *testing.T, s *Store, game string, n int) []Entry {
	t.Helper()
	entries, err := s.Top(game, n)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func points(entries []Entry) []int {
	var p []int
	for _, entry := range entries {
		p = append(p, entry.Score)
	}
	return p
}

// clock devolve os instantes em ordem e depois repete o primeiro.
func clock(instants ...time.Time) func() time.Time {
	rest := slices.Clone(instants)
	return func() time.Time {
		if len(rest) == 0 {
			return instants[0]
		}
		next := rest[0]
		rest = rest[1:]
		return next
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("GAMES_CLI_DB", "")
	for _, step := range []struct{ env, value, want string }{
		{"", "", "/h/.local/share/games-cli/scores.db"},
		{"XDG_DATA_HOME", "/x", "/x/games-cli/scores.db"},
		{"GAMES_CLI_DB", "/d/s.db", "/d/s.db"},
	} {
		if step.env != "" {
			t.Setenv(step.env, step.value)
		}
		if got := DefaultPath(); got != step.want {
			t.Errorf("DefaultPath() = %q, esperava %q", got, step.want)
		}
	}
}

func TestRecordAndQuery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "scores.db")
	s := open(t, path)
	if v, err := Version(context.Background(), s.DB()); err != nil || v != 1 {
		t.Errorf("user_version: %d %v", v, err)
	}
	var mode string
	if err := s.DB().QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode: %q %v", mode, err)
	}
	if _, ok, _ := s.Best("snake"); ok {
		t.Error("sem partidas não há recorde")
	}

	base := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s.now = clock(base, base.Add(time.Millisecond), base.Add(2*time.Millisecond), base)
	first := record(t, s, "snake", 5, 30, map[string]any{"wrap": 0, "fruits": 5})
	record(t, s, "snake", 12, 70, nil)
	record(t, s, "snake", 5, 31, nil)
	record(t, s, "outro", 99, 1, nil)

	if best, ok, err := s.Best("snake"); err != nil || !ok || best != 12 {
		t.Errorf("Best: %d %v %v", best, ok, err)
	}
	got := top(t, s, "snake", 10)
	if !slices.Equal(points(got), []int{12, 5, 5}) {
		t.Fatalf("Top: %v", got)
	}
	want := Entry{ID: first, Score: 5, PlayedAt: "2026-12-08T12:00:00.000Z", DurationS: 30, Meta: `{"fruits":5,"wrap":0}`}
	if got[1] != want {
		t.Errorf("empate, a mais antiga antes: %+v, esperava %+v", got[1], want)
	}
	if n := len(top(t, s, "snake", 2)); n != 2 {
		t.Errorf("Top(2) devolveu %d", n)
	}
	games, err := s.Games()
	if err != nil || !slices.Equal(games, []string{"outro", "snake"}) {
		t.Errorf("Games: %v %v", games, err)
	}
}

func TestCollision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scores.db")
	first, second := open(t, path), open(t, path)
	same := time.Date(2026, 12, 8, 12, 0, 0, 123e6, time.UTC)
	first.now = clock(same)
	second.now = clock(same, same.Add(time.Millisecond))

	record(t, first, "snake", 3, 4, nil)
	record(t, second, "snake", 3, 9, nil)
	var rows []string
	for _, entry := range top(t, second, "snake", 10) {
		rows = append(rows, entry.PlayedAt)
	}
	want := []string{"2026-12-08T12:00:00.123Z", "2026-12-08T12:00:00.124Z"}
	if !slices.Equal(rows, want) {
		t.Errorf("partidas: %v, esperava %v", rows, want)
	}

	second.now = clock(same)
	if _, err := second.Record("snake", 3, 10, nil); err == nil || !strings.Contains(err.Error(), "não deu para gravar o recorde") {
		t.Errorf("colisão que não se resolve: %v", err)
	}
}

// Duas primeiras execuções ao mesmo tempo disputam a troca do banco para WAL.
func TestConcurrentFirstOpen(t *testing.T) {
	for range 50 {
		path := filepath.Join(t.TempDir(), "scores.db")
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				s, err := Open(path)
				if err != nil {
					t.Error(err)
				}
				_ = s.Close()
			})
		}
		wg.Wait()
	}
}

// Um banco sem WAL, trancado por outra conexão, faz a troca para WAL esperar o
// busy_timeout (3 s) e falhar com SQLITE_BUSY. Isso não pode se repetir a cada
// retentativa: a espera total fica perto de um busy_timeout, não de dez.
func TestOpenLockedDatabaseWaitsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locked.db")
	holder, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(DELETE)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Close() })
	conn, err := holder.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.ExecContext(t.Context(), "CREATE TABLE x (a)"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	db, err := OpenDB(path)
	elapsed := time.Since(start)
	if err == nil {
		_ = db.Close()
		t.Fatal("abriu um banco trancado")
	}
	if elapsed > 8*time.Second {
		t.Errorf("esperou %v pelo banco trancado, esperava perto de 3 s: %v", elapsed, err)
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scores.db")
	s := open(t, path)
	record(t, s, "snake", 12, 1, nil)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path)
	if best, _, _ := s.Best("snake"); best != 12 {
		t.Errorf("os dados persistem: %d", best)
	}
	if _, err := s.DB().Exec("PRAGMA user_version = 7"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "mais nova") {
		t.Errorf("versão mais nova: %v", err)
	}
}

func TestNegativeVersionIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scores.db")
	s := open(t, path)
	if _, err := s.DB().Exec("PRAGMA user_version = -1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "versão do banco inválida (-1)") {
		t.Errorf("versão negativa: %v", err)
	}
}

func TestUnavailableStoreDoesNothing(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "arquivo")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(blocker, "scores.db"))
	if s != nil || err == nil || !strings.Contains(err.Error(), "banco de recordes indisponível") {
		t.Fatalf("Open: %v %v", s, err)
	}
	if id, err := s.Record("snake", 1, 1, nil); id != 0 || err != nil {
		t.Errorf("Record: %d %v", id, err)
	}
	if _, ok, _ := s.Best("snake"); ok {
		t.Error("Best")
	}
	if entries, err := s.Top("snake", 10); entries != nil || err != nil {
		t.Errorf("Top: %v %v", entries, err)
	}
	if games, err := s.Games(); games != nil || err != nil {
		t.Errorf("Games: %v %v", games, err)
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
}

func TestPathWithURICharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a b?c#d%20", "scores.db")
	record(t, open(t, path), "snake", 1, 1, nil)
	if _, err := os.Stat(path); err != nil {
		t.Errorf("o banco não ficou no caminho pedido: %v", err)
	}
}

// testdata/legacy.db foi gravado por uma versão anterior do programa.
func TestReadsLegacyDatabase(t *testing.T) {
	data, err := os.ReadFile("testdata/legacy.db")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scores.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, path)
	got := top(t, s, "snake", 10)
	if !slices.Equal(points(got), []int{42, 7, 7}) {
		t.Fatalf("Top: %v", got)
	}
	want := Entry{
		ID: 2, Score: 42, PlayedAt: "2026-12-02T10:00:00.002Z", DurationS: 95,
		Meta: `{"abandoned":1,"fruits":24,"height":20,"level":3,"scoring":2,"width":10,"wrap":0}`,
	}
	if got[0] != want {
		t.Errorf("linha: %+v, esperava %+v", got[0], want)
	}
	record(t, s, "snake", 50, 1, nil)
	if best, _, _ := s.Best("snake"); best != 50 {
		t.Errorf("grava por cima do banco antigo: %d", best)
	}
}

func TestLocalTime(t *testing.T) {
	if got := LocalTime("2026-12-05T21:03:00.123Z"); !regexp.MustCompile(`^\d\d/\d\d/2026 \d\d:\d\d$`).MatchString(got) {
		t.Errorf("LocalTime: %q", got)
	}
	if got := LocalTime("ontem"); got != "ontem" {
		t.Errorf("texto que não é data: %q", got)
	}
}

// Só o conteúdo ruim justifica trocar um banco; travado, sem permissão e afins
// não dizem nada sobre ele.
func TestUnreadable(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	openError := func(path string) error {
		store, err := Open(path)
		if err == nil {
			_ = store.Close()
		}
		return err
	}
	pragma := func(db *sql.DB, statements ...string) {
		t.Helper()
		for _, stmt := range statements {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
	}

	garbage := write("lixo.db", strings.Repeat("lixo ", 200))
	newer := filepath.Join(dir, "novo.db")
	s := open(t, newer)
	pragma(s.DB(), "PRAGMA user_version = 9")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// uma conexão com o lock exclusivo, e outra que não espera por ele
	locked := filepath.Join(dir, "travado.db")
	if err := open(t, locked).Close(); err != nil {
		t.Fatal(err)
	}
	holder, err := sql.Open("sqlite", locked)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	holder.SetMaxOpenConns(1)
	pragma(holder, "PRAGMA locking_mode = EXCLUSIVE", "BEGIN EXCLUSIVE")
	impatient, err := sql.Open("sqlite", locked+"?_pragma=busy_timeout(0)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = impatient.Close() }()
	_, busy := impatient.Exec("SELECT count(*) FROM scores")

	type unreadableCase struct {
		name string
		err  error
		want bool
	}
	cases := []unreadableCase{
		{"não é um banco", openError(garbage), true},
		{"versão mais nova", openError(newer), true},
		{"travado por outra conexão", busy, false},
		{"erro qualquer", errors.New("falhou"), false},
	}
	if os.Geteuid() != 0 { // root lê qualquer arquivo
		denied := write("sem-acesso.db", "")
		if err := os.Chmod(denied, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(denied, 0o600) })
		cases = append(cases, unreadableCase{"sem permissão", openError(denied), false})
	}
	for _, tc := range cases {
		if tc.err == nil {
			t.Errorf("%s: o erro de teste não apareceu", tc.name)
			continue
		}
		if got := Unreadable(tc.err); got != tc.want {
			t.Errorf("%s: Unreadable = %v, esperava %v (%v)", tc.name, got, tc.want, tc.err)
		}
	}
}

func TestBestByMode(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "scores.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	for _, entry := range []struct {
		points int
		meta   map[string]any
	}{
		{90, nil},
		{40, map[string]any{"mode": "pt tempo 30s"}},
		{55, map[string]any{"mode": "pt tempo 30s"}},
		{70, map[string]any{"mode": "pt tempo 15s"}},
	} {
		if _, err := store.Record("typer", entry.points, 30, entry.meta); err != nil {
			t.Fatal(err)
		}
	}
	if best, ok, _ := store.BestByMode("typer", "pt tempo 30s"); !ok || best != 55 {
		t.Errorf("BestByMode 30s: %d %v, esperava 55", best, ok)
	}
	if _, ok, _ := store.BestByMode("typer", "en tempo 30s"); ok {
		t.Error("BestByMode de um modo sem partidas")
	}
	// a partida sem meta (um mapa nil) não grava "null"
	if top, err := store.Top("typer", 1); err != nil || top[0].Meta != "" {
		t.Errorf("meta de um mapa nil: %+v %v", top, err)
	}
	if best, _, _ := store.Best("typer"); best != 90 {
		t.Errorf("Best: %d, esperava 90", best)
	}
	entries, err := store.ByMode("typer", "pt tempo 30s")
	if err != nil || len(entries) != 2 || entries[0].Score != 55 || entries[1].Score != 40 {
		t.Errorf("Of: %+v %v, esperava 55 e 40", entries, err)
	}
}

func TestBestByModeReportsUnreadableMeta(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "scores.db"))
	_, err := s.DB().Exec(`INSERT INTO scores (game, score, played_at, duration_s, meta)
		VALUES ('typer', 40, '2026-01-01T00:00:00Z', 30, 'não é json')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.BestByMode("typer", "pt tempo 30s"); err == nil || ok {
		t.Errorf("meta ilegível deveria dar erro, deu ok=%v err=%v", ok, err)
	}
}

func TestBestReportsClosedDatabase(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "scores.db"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Best("snake"); err == nil {
		t.Error("banco fechado deveria dar erro")
	}
}
