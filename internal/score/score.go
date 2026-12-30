// Package score guarda os recordes em SQLite.
//
// Se o banco não abre, Open devolve um *Store nil junto com o erro, e todos os
// métodos de um *Store nil não fazem nada: o jogo roda sem recorde.
//
// O schema é versionado por PRAGMA user_version. Um banco de versão mais nova
// que este código é recusado em vez de ser mexido.
//
// played_at é ISO-8601 UTC com milissegundos: o UNIQUE(game, played_at, score)
// deduplica o --merge do restore sem barrar duas partidas no mesmo segundo.
package score

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/hatus/go-libs/config/xdg"
	"modernc.org/sqlite" // registra o driver "sqlite", sem CGO
	sqlite3 "modernc.org/sqlite/lib"
)

// migrations[i] leva o banco da versão i para i+1.
var migrations = [][]string{
	{
		`CREATE TABLE scores (
		   id INTEGER PRIMARY KEY,
		   game TEXT NOT NULL,
		   score INTEGER NOT NULL,
		   played_at TEXT NOT NULL,
		   duration_s INTEGER,
		   meta TEXT,
		   UNIQUE (game, played_at, score)
		 )`,
		`CREATE INDEX scores_game_score ON scores (game, score DESC)`,
	},
}

// SchemaVersion é a versão do banco que este código entende.
func SchemaVersion() int { return len(migrations) }

const (
	isoLayout      = "2006-01-02T15:04:05.000Z"
	insertAttempts = 5
	openAttempts   = 10
	busyTimeout    = 3 * time.Second
)

// ErrNoPath diz que não há onde guardar o banco.
var ErrNoPath = errors.New("banco de recordes indisponível: defina GAMES_CLI_DB, ou XDG_DATA_HOME ou HOME com caminho absoluto")

// DefaultPath é GAMES_CLI_DB, senão o arquivo no diretório de dados do XDG. Sem
// caminho absoluto para o XDG, é vazio.
func DefaultPath() string {
	if path := os.Getenv("GAMES_CLI_DB"); path != "" {
		return path
	}
	dir, err := xdg.DataDir("games-cli")
	if err != nil {
		return "" // sem o Join, que poria o banco no diretório atual
	}
	return filepath.Join(dir, "scores.db")
}

// OpenDB abre o arquivo com busy_timeout e WAL, sem migrar. Usa uma conexão
// só, para o ATTACH valer nos comandos seguintes.
func OpenDB(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// URI: um caminho com ?, # ou % não pode virar parâmetro
	dsn := url.URL{
		Scheme:   "file",
		Path:     abs,
		RawQuery: fmt.Sprintf("_pragma=busy_timeout(%d)&_pragma=journal_mode(WAL)&_txlock=immediate", busyTimeout.Milliseconds()),
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := ping(db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// ping abre a conexão. A troca de um banco novo para WAL falha na hora com
// SQLITE_BUSY, sem esperar o busy_timeout, se outra execução faz o mesmo: isso
// se resolve repetindo. Um BUSY que já esperou o busy_timeout é um banco
// trancado de verdade, e repetir só multiplicaria a espera.
func ping(db *sql.DB) error {
	start := time.Now()
	for attempt := 1; ; attempt++ {
		err := db.Ping()
		sqliteErr, ok := errors.AsType[*sqlite.Error](err)
		isBusy := ok && sqliteErr.Code()&0xff == sqlite3.SQLITE_BUSY
		if !isBusy || attempt == openAttempts || time.Since(start) >= busyTimeout {
			return err
		}
		time.Sleep(time.Duration(attempt) * 10 * time.Millisecond)
	}
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Version lê o PRAGMA user_version.
func Version(ctx context.Context, db querier) (int, error) {
	var version int
	err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	return version, err
}

// VersionError diz que o banco tem uma versão que este código não entende: mais
// nova que a dele, ou inválida.
type VersionError struct{ Found int }

func (e *VersionError) Error() string {
	if e.Found < 0 {
		return fmt.Sprintf("versão do banco inválida (%d)", e.Found)
	}
	return fmt.Sprintf("versão do banco (%d) é mais nova que a do games-cli (%d)", e.Found, SchemaVersion())
}

// Unreadable diz se err é de um banco cujo conteúdo não serve: o SQLite não o
// reconhece (não é um banco, está corrompido) ou o games-cli não entende a
// versão dele. Os outros erros de abertura (travado por outra conexão, sem
// permissão, disco cheio) não dizem nada sobre o conteúdo.
func Unreadable(err error) bool {
	if _, ok := errors.AsType[*VersionError](err); ok {
		return true
	}
	if sqliteErr, ok := errors.AsType[*sqlite.Error](err); ok {
		switch sqliteErr.Code() & 0xff { // o código primário, sem a extensão
		case sqlite3.SQLITE_NOTADB, sqlite3.SQLITE_CORRUPT:
			return true
		}
	}
	return false
}

func pendingFrom(ctx context.Context, db querier) (int, error) {
	version, err := Version(ctx, db)
	isUnknown := version < 0 || version > SchemaVersion()
	if err == nil && isUnknown {
		err = &VersionError{Found: version}
	}
	return version, err
}

// Migrate aplica as migrações pendentes; falha se o banco for mais novo.
func Migrate(ctx context.Context, db *sql.DB) error {
	version, err := pendingFrom(ctx, db)
	if err != nil || version == SchemaVersion() {
		return err
	}
	tx, err := db.BeginTx(ctx, nil) // BEGIN IMMEDIATE: segura o lock de escrita
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // sem efeito depois do Commit
	// relê com o lock: outra execução pode ter migrado enquanto esperávamos
	if version, err = pendingFrom(ctx, tx); err != nil || version == SchemaVersion() {
		return err
	}
	for _, migration := range migrations[version:] {
		for _, statement := range migration {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion())); err != nil {
		return err
	}
	return tx.Commit()
}

// Store é o banco de recordes aberto.
type Store struct {
	db   *sql.DB
	path string
	now  func() time.Time
}

// Open cria o diretório e o banco se preciso, e migra.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, ErrNoPath
	}
	fail := func(err error) (*Store, error) {
		return nil, fmt.Errorf("banco de recordes indisponível (%s): %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fail(err)
	}
	db, err := OpenDB(path)
	if err != nil {
		return fail(err)
	}
	if err := Migrate(context.Background(), db); err != nil {
		return fail(errors.Join(err, db.Close()))
	}
	return &Store{db: db, path: path, now: time.Now}, nil
}

// DB é a conexão, para o backup. O Store não pode ser nil.
func (s *Store) DB() *sql.DB { return s.db }

// Close fecha o banco.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	return s.db.Close()
}

// Record grava uma partida e devolve o id da linha. meta vira JSON (um mapa ou
// um struct do jogo); nil não grava meta.
func (s *Store) Record(game string, points, durationS int, meta any) (int64, error) {
	if s == nil {
		return 0, nil
	}
	id, err := s.insert(game, points, durationS, meta)
	if err != nil {
		return 0, fmt.Errorf("não deu para gravar o recorde (%s): %w", s.path, err)
	}
	return id, nil
}

func (s *Store) insert(game string, points, durationS int, meta any) (int64, error) {
	var encoded any                    // NULL sem meta
	payload, err := json.Marshal(meta) // chaves de mapa em ordem alfabética
	if err != nil {
		return 0, err
	}
	if string(payload) != "null" { // nil, inclusive um mapa nil
		encoded = string(payload)
	}
	// partidas distintas podem ter a mesma pontuação no mesmo milissegundo
	for attempt := range insertAttempts {
		if attempt > 0 {
			time.Sleep(time.Millisecond)
		}
		result, err := s.db.Exec(
			"INSERT OR IGNORE INTO scores (game, score, played_at, duration_s, meta) VALUES (?, ?, ?, ?, ?)",
			game, points, s.now().UTC().Format(isoLayout), durationS, encoded)
		if err != nil {
			return 0, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if affected > 0 {
			return result.LastInsertId()
		}
	}
	return 0, errors.New("nenhuma linha inserida após cinco tentativas")
}

// Best é a maior pontuação do jogo; false se não há partidas. Com erro na
// consulta, quem chama não sabe o recorde e não pode anunciar um novo.
func (s *Store) Best(game string) (int, bool, error) {
	return s.maxScore("SELECT MAX(score) FROM scores WHERE game = ?", game)
}

// BestByMode é o Best só das partidas de um modo (meta.mode). Uma partida com meta
// que não é JSON faz a consulta falhar.
func (s *Store) BestByMode(game, mode string) (int, bool, error) {
	return s.maxScore("SELECT MAX(score) FROM scores WHERE game = ? AND json_extract(meta, '$.mode') = ?", game, mode)
}

func (s *Store) maxScore(query string, args ...any) (int, bool, error) {
	if s == nil {
		return 0, false, nil
	}
	var best sql.NullInt64
	if err := s.db.QueryRow(query, args...).Scan(&best); err != nil {
		return 0, false, fmt.Errorf("não deu para ler o recorde (%s): %w", s.path, err)
	}
	return int(best.Int64), best.Valid, nil
}

// Entry é uma partida gravada.
type Entry struct {
	ID        int64
	Score     int
	PlayedAt  string
	DurationS int
	Meta      string
}

// Top são as limit melhores partidas do jogo; no empate, a mais antiga antes.
func (s *Store) Top(game string, limit int) ([]Entry, error) {
	return s.entries(`FROM scores WHERE game = ? ORDER BY score DESC, played_at ASC LIMIT ?`, game, limit)
}

// ByMode são todas as partidas de um modo (meta.mode), na ordem do Top.
func (s *Store) ByMode(game, mode string) ([]Entry, error) {
	return s.entries(`FROM scores WHERE game = ? AND json_extract(meta, '$.mode') = ?
		ORDER BY score DESC, played_at ASC`, game, mode)
}

// entries lê as partidas que from (do FROM em diante) escolhe.
func (s *Store) entries(from string, args ...any) ([]Entry, error) {
	if s == nil {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT id, score, played_at, COALESCE(duration_s, 0), COALESCE(meta, '') `+from, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var entries []Entry
	for rows.Next() {
		var entry Entry
		if err := rows.Scan(&entry.ID, &entry.Score, &entry.PlayedAt, &entry.DurationS, &entry.Meta); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// Games são os jogos que têm partidas, em ordem alfabética.
func (s *Store) Games() ([]string, error) {
	if s == nil {
		return nil, nil
	}
	rows, err := s.db.Query("SELECT DISTINCT game FROM scores ORDER BY game")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var games []string
	for rows.Next() {
		var game string
		if err := rows.Scan(&game); err != nil {
			return nil, err
		}
		games = append(games, game)
	}
	return games, rows.Err()
}

// LocalTime mostra um played_at no fuso local, como "05/12/2026 18:03". Texto
// que não é uma data volta como veio.
func LocalTime(playedAt string) string {
	parsed, err := time.Parse(time.RFC3339, playedAt)
	if err != nil {
		return playedAt
	}
	return parsed.Local().Format("02/01/2006 15:04")
}
