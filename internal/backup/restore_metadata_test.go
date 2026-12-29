package backup

import "testing"

// O backup escolhe os nomes dos objetos dele. Um que se chame como uma tabela
// de metadados do SQLite não pode responder no lugar dela.

const (
	fakeTableList = `CREATE TABLE pragma_table_list (schema TEXT, name TEXT, type TEXT);
		INSERT INTO pragma_table_list VALUES ('main', 'scores', 'table')`
	fakeTableXinfo = `CREATE TABLE pragma_table_xinfo (name TEXT, hidden INTEGER);
		INSERT INTO pragma_table_xinfo VALUES ('id', 0), ('game', 0), ('score', 0),
			('played_at', 0), ('duration_s', 0), ('meta', 0)`
	importedRow = `INSERT INTO scores (id, game, score, played_at) VALUES (7, 'snake', 500, '2026-02-01T00:00:00.000Z')`
)

// viewScores troca scores por uma view com as mesmas seis colunas.
var viewScores = []string{
	"ALTER TABLE scores RENAME TO real_scores",
	"CREATE VIEW scores AS SELECT * FROM real_scores",
}

func TestRestoreIgnoresShadowedTableList(t *testing.T) {
	refusedInEveryState(t, func(testEnv env) string {
		statements := append([]string{importedRow, fakeTableList}, viewScores...)
		return testEnv.backupDatabase(statements...)
	}, "scores", "view")
}

func TestRestoreIgnoresShadowedTableXinfo(t *testing.T) {
	refusedInEveryState(t, func(testEnv env) string {
		return testEnv.backupDatabase(importedRow, fakeTableXinfo,
			"ALTER TABLE scores ADD COLUMN extra TEXT")
	}, "colunas inesperadas em scores")
}

func TestRestoreIgnoresShadowedXinfoOnGeneratedColumn(t *testing.T) {
	refusedInEveryState(t, func(testEnv env) string {
		return testEnv.backupDatabase(importedRow, fakeTableXinfo,
			"ALTER TABLE scores ADD COLUMN extra TEXT GENERATED ALWAYS AS (game)")
	}, "scores", "gerada")
}

// Objetos extras com esses nomes continuam permitidos: não são importados.
func TestRestoreAcceptsObjectsNamedAsPragmas(t *testing.T) {
	acceptedInEveryState(t, func(testEnv env) string {
		return testEnv.backupDatabase(importedRow, fakeTableList, fakeTableXinfo)
	})
}
