package backup

import (
	"context"
	"database/sql/driver"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/hatus/games-cli/internal/score"
)

// manyRows é grande o bastante para a interrupção chegar no meio da cópia.
const (
	manyRows       = 10_000
	insertManyRows = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 10000)
		INSERT INTO scores (id, game, score, played_at)
		SELECT i, 'snake', i, '2026-01-02T03:04:05.000Z' FROM n`
)

// insertObserver recebe cada linha inserida em scores num banco sob dir. O hook
// do driver é global e não sai: o teste troca o observador.
type insertObserver struct {
	dir      string
	onInsert func(rows int64)
	rows     atomic.Int64
}

var observer atomic.Pointer[insertObserver]

var registerInsertHook = sync.OnceFunc(func() {
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
		parsed, err := url.Parse(dsn)
		if err != nil {
			return driver.ErrBadConn
		}
		watching := observer.Load()
		if watching == nil || !strings.HasPrefix(parsed.Path, watching.dir+string(filepath.Separator)) {
			return nil
		}
		hooks, ok := conn.(sqlite.HookRegisterer)
		if !ok {
			return driver.ErrBadConn
		}
		// o scores.db extraído do backup é a origem: inserir nele não é copiar
		isSource := filepath.Base(parsed.Path) == "scores.db" &&
			strings.HasPrefix(filepath.Base(filepath.Dir(parsed.Path)), "games-cli-restore.")
		hooks.RegisterPreUpdateHook(func(data sqlite.SQLitePreUpdateData) {
			isCopy := data.Op == sqlite3.SQLITE_INSERT && data.TableName == "scores" &&
				(!isSource || data.DatabaseName != "main")
			if !isCopy {
				return
			}
			if rows := watching.rows.Add(1); watching.onInsert != nil {
				watching.onInsert(rows)
			}
		})
		return nil
	})
})

func observeInserts(t *testing.T, dir string, onInsert func(rows int64)) *insertObserver {
	t.Helper()
	registerInsertHook()
	watching := &insertObserver{dir: dir, onInsert: onInsert}
	observer.Store(watching)
	t.Cleanup(func() { observer.Store(nil) })
	return watching
}

// cancelOnSecondRow cancela no meio da cópia. Depois disso, cede o processador a
// cada linha, para a goroutine que interrompe o SQLite rodar mesmo com um só.
func cancelOnSecondRow(cancel context.CancelFunc) func(int64) {
	return func(rows int64) {
		if rows == 2 {
			cancel()
		}
		if rows >= 2 {
			runtime.Gosched()
		}
	}
}

// Controle dos oráculos, sem o Restore: o observador vê a cópia, o cancelamento
// a interrompe, uma cópia que ignora o contexto é denunciada por completar as
// linhas, e o banco copiado e fechado é reconhecido como canônico. Não prova
// nada sobre o Restore.
func TestInsertObserverDetectsIgnoredContext(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		ignoresCtx bool
	}{{"com o contexto cancelado", false}, {"com context.Background", true}} {
		t.Run(testCase.name, func(t *testing.T) {
			testEnv, _ := standard(t)
			source := filepath.Join(t.TempDir(), "origem.db")
			testEnv.write(source, testEnv.backupDatabase(insertManyRows))
			tmp := t.TempDir()
			canceled, cancel := context.WithCancel(t.Context())
			defer cancel()
			watching := observeInserts(t, tmp, cancelOnSecondRow(cancel))
			store, err := score.Open(filepath.Join(tmp, "destino.db"))
			testEnv.must(err)
			defer func() { _ = store.Close() }()
			fresh := testEnv.schema(filepath.Join(tmp, "destino.db"))
			db := store.DB()
			_, err = db.Exec("ATTACH DATABASE ? AS b", source)
			testEnv.must(err)
			copyCtx := canceled
			if testCase.ignoresCtx {
				copyCtx = context.Background()
			}

			_, err = db.ExecContext(copyCtx, "INSERT INTO main.scores SELECT * FROM b.scores")

			var persisted int
			testEnv.must(db.QueryRow("SELECT COUNT(*) FROM main.scores").Scan(&persisted))
			rows := watching.rows.Load()
			if testCase.ignoresCtx {
				if err != nil || rows != manyRows || persisted != manyRows {
					t.Errorf("sem contexto: %v, %d linhas, %d gravadas", err, rows, persisted)
				}
				testEnv.must(store.Close())
				if !testEnv.canonicalUnder(tmp, fresh, manyRows) {
					t.Error("o banco copiado e fechado não foi reconhecido")
				}
				return
			}
			if !errors.Is(err, context.Canceled) || rows < 2 || rows >= manyRows || persisted != 0 {
				t.Errorf("cancelada: %v, %d linhas, %d gravadas", err, rows, persisted)
			}
		})
	}
}

// canonicalUnder procura em dir um banco fechado, com o esquema de um novo e
// rows partidas no arquivo principal. Lê uma cópia só desse arquivo: o que
// estiver num -wal não conta.
func (e env) canonicalUnder(dir string, fresh []string, rows int) bool {
	e.t.Helper()
	found := false
	e.must(filepath.WalkDir(dir, func(path string, dirEntry fs.DirEntry, err error) error {
		if err != nil || !dirEntry.Type().IsRegular() {
			return err
		}
		content := e.read(path)
		if !strings.HasPrefix(content, "SQLite format 3\x00") {
			return nil
		}
		if info, err := os.Stat(path + "-wal"); err == nil && info.Size() > 0 {
			return nil
		}
		duplicate := filepath.Join(e.t.TempDir(), "copia.db")
		e.write(duplicate, content)
		if slices.Equal(e.schema(duplicate), fresh) &&
			len(e.query(duplicate, "SELECT quote(id) FROM scores")) == rows {
			found = true
		}
		return nil
	}))
	return found
}

// A cópia para o banco canônico termina, e ele é fechado, antes do passo que não
// se desfaz. A origem tem uma tabela a mais, para não passar por canônica.
func TestRestoreCopiesIntoCanonicalBeforePointOfNoReturn(t *testing.T) {
	for _, current := range currentStates {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			database := testEnv.backupDatabase(insertManyRows, "CREATE TABLE intrusa (x)")
			opts := testEnv.prepare(current, testEnv.backupWith(database))
			empty := filepath.Join(t.TempDir(), "novo.db")
			testEnv.write(empty, testEnv.backupDatabase())
			fresh := testEnv.schema(empty)
			tmp := isolateTmp(t)
			watching := observeInserts(t, tmp, nil)
			var copied int64
			isCanonical := false
			opts.onNoReturn = func() {
				copied = watching.rows.Load()
				isCanonical = testEnv.canonicalUnder(tmp, fresh, manyRows)
			}

			testEnv.restore(opts)

			if copied != manyRows {
				t.Errorf("linhas copiadas no temporário antes do passo sem volta: %d, esperava %d", copied, manyRows)
			}
			if !isCanonical {
				t.Error("não havia um banco canônico fechado no temporário")
			}
		})
	}
}

// Cancelar com a cópia em curso interrompe o restore sem mudar nada. Uma cópia
// que ignore o contexto do restore completa as linhas e reprova.
func TestRestoreCancelDuringCanonicalCopy(t *testing.T) {
	for _, current := range currentStates {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			database := testEnv.backupDatabase(insertManyRows)
			opts := testEnv.prepare(current, testEnv.backupWith(database))
			tmp := isolateTmp(t)
			canceled, cancel := context.WithCancel(t.Context())
			defer cancel()
			watching := observeInserts(t, tmp, cancelOnSecondRow(cancel))

			err := testEnv.refused(canceled, current, opts)

			switch rows := watching.rows.Load(); {
			case rows < 2:
				t.Errorf("a cópia para o banco canônico não começou: %d linhas", rows)
			case rows >= manyRows:
				t.Errorf("a cópia terminou apesar do cancelamento: %d linhas", rows)
			}
			if !errors.Is(err, errInterrupted) {
				t.Errorf("restore cancelado: %v", err)
			}
		})
	}
}
