package backup

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/hatus/games-cli/internal/score"
)

// looseDatabase tem scores sem tipo declarado em score e duration_s: os valores
// ficam no backup como foram escritos, e a conversão acontece na cópia.
func (e env) looseDatabase(values string) string {
	e.t.Helper()
	return e.backupDatabase(
		"DROP TABLE scores",
		"CREATE TABLE scores (id INTEGER, game TEXT, score, played_at TEXT, duration_s, meta TEXT)",
		"INSERT INTO scores VALUES "+values)
}

func looseRow(id, points, duration string) string {
	return fmt.Sprintf("(%s, 'snake', %s, '2026-01-02T03:04:05.000Z', %s, NULL)", id, points, duration)
}

func TestRestoreRefusesValuesThatWouldChange(t *testing.T) {
	for _, testCase := range []struct{ name, row, column string }{
		{"zeros à esquerda", looseRow("7", "'0042'", "1"), "score"},
		{"espaços", looseRow("7", "' 42 '", "1"), "score"},
		{"fracionário em texto", looseRow("7", "'1.5'", "1"), "score"},
		{"fracionário", looseRow("7", "1.5", "1"), "score"},
		{"fora da faixa", looseRow("7", "'9223372036854775808'", "1"), "score"},
		{"não numérico", looseRow("7", "'abc'", "1"), "score"},
		{"blob", looseRow("7", "x'3432'", "1"), "score"},
		{"duração não numérica", looseRow("7", "42", "'abc'"), "duration_s"},
		{"duração fracionária", looseRow("7", "42", "1.5"), "duration_s"},
		{"id nulo", looseRow("NULL", "42", "1"), "id"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			testEnv, _ := standard(t)
			opts := testEnv.prepare(currentReplaced, testEnv.backupWith(testEnv.looseDatabase(testCase.row)))
			isolateTmp(t)

			err := testEnv.refused(t.Context(), currentReplaced, opts)

			wantRefusal(t, err, "scores", "coluna "+testCase.column)
		})
	}
}

// Texto que é a escrita exata de um inteiro, e real sem fração, viram inteiros
// sem perda, e as três leituras de recorde os ordenam como números.
func TestRestoreAcceptsLosslessValues(t *testing.T) {
	const rows = `(1, 'typer', '42', '2026-01-01T00:00:00.000Z', '3', '{"mode":"words"}'),
		(2, 'typer', 100.0, '2026-01-01T00:00:01.000Z', NULL, '{"mode":"time"}'),
		(3, 'typer', '-7', '2026-01-01T00:00:02.000Z', 0, '{"mode":"words"}'),
		(4, 'typer', 9, '2026-01-01T00:00:03.000Z', 2, '{"mode":"words"}')`
	testEnv, _ := standard(t)
	opts := testEnv.prepare(currentReplaced, testEnv.backupWith(testEnv.looseDatabase(rows)))

	testEnv.restore(opts)

	store, err := score.Open(testEnv.db)
	testEnv.must(err)
	defer func() { testEnv.must(store.Close()) }()
	entries, err := store.Top("typer", 10)
	testEnv.must(err)
	var points []int
	for _, entry := range entries {
		points = append(points, entry.Score)
	}
	if want := []int{100, 42, 9, -7}; !slices.Equal(points, want) {
		t.Errorf("Top: %v, esperava %v", points, want)
	}
	if best, ok, err := store.Best("typer"); best != 100 || !ok || err != nil {
		t.Errorf("Best: %d %v %v", best, ok, err)
	}
	if best, ok, err := store.BestByMode("typer", "words"); best != 42 || !ok || err != nil {
		t.Errorf("BestByMode: %d %v %v", best, ok, err)
	}
}

// Nomes no SQLite não distinguem maiúsculas: a view é recusada antes da migração.
func TestRestoreRefusesViewNamedInAnotherCase(t *testing.T) {
	testEnv, _ := standard(t)
	database := string(testEnv.databaseBytes("CREATE TABLE real (x)", "CREATE VIEW Scores AS SELECT * FROM real"))
	opts := testEnv.prepare(currentReplaced, testEnv.backupWith(database))
	isolateTmp(t)

	err := testEnv.refused(t.Context(), currentReplaced, opts)

	wantRefusal(t, err, "scores")
}

// Versão e esquema que não combinam são recusados pelo restore, e não por uma
// falha da migração ou da cópia.
func TestRestoreRefusesVersionSchemaMismatch(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		database func(env) string
		cause    string
	}{
		{"versão 0 com scores", func(testEnv env) string {
			return testEnv.backupDatabase("PRAGMA user_version = 0")
		}, "já existe"},
		{"versão 1 sem scores", func(testEnv env) string {
			return testEnv.backupDatabase("DROP TABLE scores")
		}, "falta a tabela"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			testEnv, _ := standard(t)
			opts := testEnv.prepare(currentReplaced, testEnv.backupWith(testCase.database(testEnv)))
			isolateTmp(t)

			err := testEnv.refused(t.Context(), currentReplaced, opts)

			wantRefusal(t, err, "scores", testCase.cause)
		})
	}
}

// Os arquivos que o restore cria nascem privados, inclusive quando há uma sobra
// do arquivo de troca.
func TestRestoreCreatesPrivateFiles(t *testing.T) {
	commonUmask(t)
	for _, current := range []string{currentUnreadable, currentNewer, currentMissing, currentMergedMissing} {
		t.Run(current, func(t *testing.T) {
			testEnv, file := standard(t)
			opts := testEnv.prepare(current, file)
			testEnv.must(os.Remove(testEnv.yaml("snake.yaml")))
			part := fmt.Sprintf("%s.restore-%d", testEnv.db, os.Getpid())
			testEnv.write(part, "sobra")
			testEnv.share(part)

			testEnv.restore(opts)

			testEnv.wantPrivate(testEnv.db, testEnv.yaml("snake.yaml"))
		})
	}
}

// --force sobrescreve o conteúdo do .yaml sem mudar o modo que a pessoa deu.
func TestRestoreForceKeepsYAMLMode(t *testing.T) {
	testEnv, file := standard(t)
	testEnv.share(testEnv.yaml("snake.yaml"))
	opts := testEnv.options(file)
	opts.Force = true

	testEnv.restore(opts)

	info, err := os.Stat(testEnv.yaml("snake.yaml"))
	testEnv.must(err)
	if mode := info.Mode().Perm(); mode != 0o644 {
		t.Errorf("modo do snake.yaml: %04o, esperava 0644", mode)
	}
}
