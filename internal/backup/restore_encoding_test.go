package backup

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// encodedDatabase cria um banco na codificação dada, fixada antes da primeira
// tabela, e confere que ela valeu.
func (e env) encodedDatabase(encoding string, statements ...string) string {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), "codificado.db")
	db, err := sql.Open("sqlite", path)
	e.must(err)
	db.SetMaxOpenConns(1)
	for _, statement := range append([]string{"PRAGMA encoding = '" + encoding + "'"}, statements...) {
		_, err := db.Exec(statement)
		e.must(err)
	}
	var found string
	e.must(db.QueryRow("PRAGMA encoding").Scan(&found))
	if found != encoding {
		e.t.Fatalf("fixture: codificação %q, esperava %q", found, encoding)
	}
	e.must(db.Close())
	return e.read(path)
}

func TestRestoreRefusesUTF16(t *testing.T) {
	versions := map[string][]string{
		"versão atual": {
			`CREATE TABLE scores (id INTEGER PRIMARY KEY, game TEXT NOT NULL, score INTEGER NOT NULL,
				played_at TEXT NOT NULL, duration_s INTEGER, meta TEXT, UNIQUE (game, played_at, score))`,
			importedRow,
			"PRAGMA user_version = 1",
		},
		"versão 0": {"CREATE TABLE outra (texto TEXT)"},
	}
	for _, encoding := range []string{"UTF-16le", "UTF-16be"} {
		for version, statements := range versions {
			t.Run(encoding+"/"+version, func(t *testing.T) {
				refusedInEveryState(t, func(testEnv env) string {
					return testEnv.encodedDatabase(encoding, statements...)
				}, encoding, "UTF-8")
			})
		}
	}
}
