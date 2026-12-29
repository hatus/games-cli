package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hatus/games-cli/internal/score"
)

// Provas do restore por um banco canônico: nenhum objeto do banco recebido
// chega ao banco do usuário, e nenhuma linha se perde em silêncio. O
// cancelamento está em restore_cancel_test.go e os modos em
// restore_private_test.go.

const (
	// insertGame grava uma partida (pontos 500, id 7) nas fixtures.
	insertGame = `INSERT INTO scores (id, game, score, played_at, duration_s, meta)
		VALUES (7, 'snake', 500, '2026-01-02T03:04:05.000Z', 10, NULL)`
	// plainScores é a tabela scores sem NOT NULL nem UNIQUE.
	plainScores = `(id INTEGER PRIMARY KEY, game TEXT, score INTEGER, played_at TEXT, duration_s INTEGER, meta TEXT)`
	// dumpRows e dumpGames mostram o tipo e o valor de cada coluna, com e sem id.
	dumpRows = `SELECT typeof(id) || ':' || quote(id) || ' ' || ` + gameDump + ` FROM scores ORDER BY id`
	gameDump = `typeof(game) || ':' || quote(game) || ' ' || typeof(score) || ':' || quote(score) || ' ' ||
		typeof(played_at) || ':' || quote(played_at) || ' ' || typeof(duration_s) || ':' || quote(duration_s) || ' ' ||
		typeof(meta) || ':' || quote(meta)`
	dumpGames = `SELECT ` + gameDump + ` FROM scores ORDER BY played_at, game, score`
)

// backupDatabase devolve um scores.db do games-cli, na versão atual, alterado por
// statements.
func (e env) backupDatabase(statements ...string) string {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), "fixture.db")
	store, err := score.Open(path)
	e.must(err)
	for _, statement := range statements {
		_, err := store.DB().Exec(statement)
		e.must(err)
	}
	var check string
	e.must(store.DB().QueryRow("PRAGMA integrity_check").Scan(&check))
	if check != "ok" {
		e.t.Fatalf("fixture inválida: integrity_check = %q", check)
	}
	e.must(store.Close()) // o último Close grava o -wal no arquivo principal
	return e.read(path)
}

// backupWith monta um backup com um só scores.db e dois .yaml: um que a
// instalação não tem e um snake.yaml diferente do dela. O helper archive não
// serve aqui, porque já inclui o scores.db da instalação.
func (e env) backupWith(database string) string {
	e.t.Helper()
	items := []item{
		{name: manifest, data: `{"app":"games-cli","format":1}`},
		{name: "scores.db", data: database},
		{name: "conf/novo.yaml", data: "a: 1\n"},
		{name: "conf/snake.yaml", data: "board: 30x15\n"},
	}
	entries := make([]entry, 0, len(items))
	for _, it := range items {
		entries = append(entries, entry{it.name, []byte(it.data)})
	}
	file := filepath.Join(e.t.TempDir(), "hostil.tar.gz")
	e.must(writeArchive(file, entries))
	want := []string{manifest, "scores.db", "conf/novo.yaml", "conf/snake.yaml"}
	if got := e.names(file); !slices.Equal(got, want) {
		e.t.Fatalf("fixture: entradas %v", got)
	}
	return file
}

// query devolve as linhas de uma consulta de uma coluna de texto.
func (e env) query(path, statement string) []string {
	e.t.Helper()
	db, err := score.OpenDB(path)
	e.must(err)
	defer func() { e.must(db.Close()) }()
	rows, err := db.Query(statement)
	e.must(err)
	defer func() { _ = rows.Close() }()
	var found []string
	for rows.Next() {
		var line string
		e.must(rows.Scan(&line))
		found = append(found, line)
	}
	e.must(rows.Err())
	return found
}

// probe consulta uma cópia do banco, sem tocar na fixture.
func (e env) probe(database, statement string) []string {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), "probe.db")
	e.write(path, database)
	return e.query(path, statement)
}

// schema são os objetos do banco em path.
func (e env) schema(path string) []string {
	e.t.Helper()
	return e.query(path, "SELECT type || ' ' || name || ' ' || COALESCE(sql, '') FROM sqlite_schema ORDER BY type, name")
}

// wantCanonical confere que o banco atual tem o esquema e a versão de um
// recém-criado.
func (e env) wantCanonical() {
	e.t.Helper()
	fresh := filepath.Join(e.t.TempDir(), "novo.db")
	store, err := score.Open(fresh)
	e.must(err)
	e.must(store.Close())
	const version = "PRAGMA user_version"
	if got, want := e.query(e.db, version), e.query(fresh, version); !slices.Equal(got, want) {
		e.t.Errorf("versão do banco restaurado: %v, esperava %v", got, want)
	}
	if got, want := e.schema(e.db), e.schema(fresh); !slices.Equal(got, want) {
		e.t.Errorf("esquema do banco restaurado:\n%q\nesperava o de um banco novo:\n%q", got, want)
	}
}

// Estados do banco atual antes do restore.
const (
	currentReplaced      = "substituição"
	currentMerged        = "junção"
	currentUnreadable    = "banco ilegível"
	currentNewer         = "banco de versão mais nova"
	currentMissing       = "sem banco"
	currentMergedMissing = "junção sem banco"
)

var currentStates = []string{
	currentReplaced, currentMerged, currentUnreadable, currentNewer, currentMissing, currentMergedMissing,
}

// prepare deixa o banco atual no estado dado e devolve as opções do restore.
func (e env) prepare(current, file string) Options {
	e.t.Helper()
	opts := e.options(file)
	opts.Merge = current == currentMerged || current == currentMergedMissing
	switch current {
	case currentUnreadable:
		e.write(e.db, strings.Repeat("lixo ", 200))
		if store, err := score.Open(e.db); !score.Unreadable(err) {
			_ = store.Close()
			e.t.Fatalf("fixture: o banco deveria ser ilegível: %v", err)
		}
	case currentNewer:
		e.exec(e.db, "PRAGMA user_version = 9")
	case currentMissing, currentMergedMissing:
		e.must(os.Remove(e.db))
	}
	return opts
}

// exec roda os comandos no banco em path e o fecha.
func (e env) exec(path string, statements ...string) {
	e.t.Helper()
	db, err := score.OpenDB(path)
	e.must(err)
	defer func() { e.must(db.Close()) }()
	for _, statement := range statements {
		_, err := db.Exec(statement)
		e.must(err)
	}
}

// play deixa no banco atual o que um restore recusado não pode perder: uma
// partida que só está no -wal, com a conexão do jogo aberta. Sem banco legível,
// deixa um -wal qualquer ao lado do ilegível.
func (e env) play(current string) {
	e.t.Helper()
	switch current {
	case currentUnreadable:
		e.write(e.db+"-wal", "resto de um -wal")
	case currentReplaced, currentMerged, currentNewer:
		playing, err := score.OpenDB(e.db)
		e.must(err)
		e.t.Cleanup(func() { _ = playing.Close() })
		_, err = playing.Exec(`INSERT INTO scores (game, score, played_at) VALUES ('snake', 30, '2026-01-03T00:00:00.000Z')`)
		e.must(err)
		if info, err := os.Stat(e.db + "-wal"); err != nil || info.Size() == 0 {
			e.t.Fatalf("fixture: a partida deveria estar no -wal: %v %v", info, err)
		}
	}
}

// tree é o modo e o conteúdo de cada arquivo da instalação. O -shm fica de fora:
// é o índice do -wal, e qualquer leitura o reescreve.
func (e env) tree() map[string]string {
	e.t.Helper()
	found := map[string]string{}
	e.must(filepath.WalkDir(e.dir, func(path string, dirEntry fs.DirEntry, err error) error {
		if err != nil || strings.HasSuffix(path, "-shm") {
			return err
		}
		info, err := dirEntry.Info()
		if err != nil {
			return err
		}
		content := ""
		if info.Mode().IsRegular() {
			content = e.read(path)
		}
		found[path] = info.Mode().String() + " " + content
		return nil
	}))
	return found
}

func isolateTmp(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	return tmp
}

// refused roda um restore que precisa parar antes do passo que não se desfaz,
// sem mudar nada na instalação: banco, -wal, partidas, .yaml, .bak e
// temporários. Pede Force, para que um .yaml restaurado apareça. Quem chama já
// apontou o TMPDIR para um diretório vazio.
func (e env) refused(restoreCtx context.Context, current string, opts Options) error {
	e.t.Helper()
	e.write(e.yaml("snake.yaml"), "board: auto\n")
	e.play(current)
	isReadable := current == currentReplaced || current == currentMerged || current == currentNewer
	var rows []string
	before := e.tree()
	if isReadable {
		rows = e.query(e.db, dumpRows)
	}
	opts.Force = true
	reachedNoReturn := false
	opts.onNoReturn = func() { reachedNoReturn = true }

	report, err := Restore(restoreCtx, opts)

	if err == nil {
		e.t.Errorf("o restore aceitou o backup: %q", report)
	}
	if reachedNoReturn {
		e.t.Error("o restore chegou ao passo que não se desfaz")
	}
	after := e.tree()
	for path := range maps.Keys(after) {
		if _, ok := before[path]; !ok {
			e.t.Errorf("o restore criou %s", path)
		}
	}
	for path, content := range before {
		if after[path] != content {
			e.t.Errorf("o restore mudou ou apagou %s", path)
		}
	}
	if isReadable {
		if got := e.query(e.db, dumpRows); !slices.Equal(got, rows) {
			e.t.Errorf("partidas do banco atual: %q, eram %q", got, rows)
		}
	}
	left, readErr := os.ReadDir(os.TempDir())
	e.must(readErr)
	if len(left) != 0 {
		e.t.Errorf("sobrou no temporário: %v", left)
	}
	return err
}

// wantRefusal exige a recusa do próprio restore, pela causa dada, e não uma
// falha incidental de outra etapa.
func wantRefusal(t *testing.T, err error, causes ...string) {
	t.Helper()
	if err == nil {
		return // o refused já acusou
	}
	message := err.Error()
	// citar o arquivo scores.db não diz nada sobre a tabela scores
	explained := strings.ReplaceAll(message, "scores.db", "")
	for _, part := range append([]string{"backup recusado"}, causes...) {
		if !strings.Contains(explained, part) {
			t.Errorf("recusa por outro motivo: %q não contém %q", message, part)
		}
	}
	for _, incidental := range []string{"banco corrompido", "already exists"} {
		if strings.Contains(message, incidental) {
			t.Errorf("falha incidental (%s): %q", incidental, message)
		}
	}
	if errors.Is(err, errInterrupted) {
		t.Errorf("recusa sem cancelamento não é interrupção: %v", err)
	}
}

// refusedInEveryState confere a recusa nos seis estados do banco atual.
func refusedInEveryState(t *testing.T, database func(env) string, causes ...string) {
	t.Helper()
	for _, current := range currentStates {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			opts := testEnv.prepare(current, testEnv.backupWith(database(testEnv)))
			isolateTmp(t)

			err := testEnv.refused(t.Context(), current, opts)

			wantRefusal(t, err, causes...)
		})
	}
}

// acceptedInEveryState é o controle positivo: o backup válido passa nos seis
// estados. O esquema final é conferido pelo TestRestoreDropsForeignObjects.
func acceptedInEveryState(t *testing.T, database func(env) string) {
	t.Helper()
	for _, current := range currentStates {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			opts := testEnv.prepare(current, testEnv.backupWith(database(testEnv)))

			testEnv.restore(opts)

			if got := testEnv.query(testEnv.db, "SELECT quote(score) FROM scores WHERE id = 7 OR score = 500"); len(got) != 1 {
				t.Errorf("partida do backup: %v", got)
			}
		})
	}
}

// uncommon são os scores que não são uma tabela comum.
var uncommon = []struct {
	name       string
	kind       string // o que pragma_table_list diz de scores
	statements []string
}{
	{"view", "view", []string{
		"CREATE TABLE real " + plainScores,
		"CREATE VIEW scores AS SELECT * FROM real",
		strings.Replace(insertGame, "INTO scores", "INTO real", 1),
	}},
	{"tabela virtual", "virtual", []string{
		"CREATE VIRTUAL TABLE scores USING fts5(id, game, score, played_at, duration_s, meta)",
		insertGame,
	}},
}

// wantKind é a pré-condição: a fixture é o que diz e o SQLite a lê normalmente.
func (e env) wantKind(database, kind string) {
	e.t.Helper()
	got := e.probe(database, "SELECT type FROM pragma_table_list WHERE schema = 'main' AND name = 'scores'")
	read := e.probe(database, "SELECT score || ' ' || id || game || played_at FROM scores")
	if !slices.Equal(got, []string{kind}) || len(read) != 1 {
		e.t.Fatalf("fixture: tipo %q, linhas %q", got, read)
	}
}

// scores precisa ser uma tabela comum: view e tabela virtual são recusadas.
func TestRestoreRefusesUncommonScores(t *testing.T) {
	for _, testCase := range uncommon {
		t.Run(testCase.name, func(t *testing.T) {
			refusedInEveryState(t, func(testEnv env) string {
				database := testEnv.backupDatabase(append([]string{"DROP TABLE scores"}, testCase.statements...)...)
				testEnv.wantKind(database, testCase.kind)
				return database
			}, "scores")
		})
	}
}

// Num backup de versão 0 o tipo é conferido antes da migração: a recusa não pode
// ser a colisão do CREATE TABLE.
func TestRestoreRefusesViewInOlderBackup(t *testing.T) {
	for _, testCase := range uncommon {
		t.Run(testCase.name, func(t *testing.T) {
			refusedInEveryState(t, func(testEnv env) string {
				database := string(testEnv.databaseBytes(testCase.statements...))
				testEnv.wantKind(database, testCase.kind)
				return database
			}, "scores")
		})
	}
}

// Controle da versão 0: objetos a mais, inclusive view e gatilho, são aceitos na
// origem e não são importados.
func TestRestoreAcceptsOlderBackupWithExtraObjects(t *testing.T) {
	testEnv, _ := standard(t)
	database := string(testEnv.databaseBytes(
		"CREATE TABLE x (y)",
		"CREATE VIEW espia AS SELECT * FROM x",
		"CREATE TRIGGER trava BEFORE INSERT ON x BEGIN SELECT RAISE(ABORT, 'travado'); END",
	))

	testEnv.restore(testEnv.options(testEnv.backupWith(database)))

	testEnv.wantCanonical()
	testEnv.wantScores("banco migrado, vazio")
}

// generatedDatabase é o scores do games-cli, com as mesmas restrições, em que a
// definição de score e as colunas a mais vêm de quem chama.
func (e env) generatedDatabase(scoreColumn, extraColumn, insert string) string {
	e.t.Helper()
	return e.backupDatabase(
		"DROP TABLE scores",
		fmt.Sprintf(`CREATE TABLE scores (id INTEGER PRIMARY KEY, game TEXT NOT NULL, %s,
			played_at TEXT NOT NULL, duration_s INTEGER, meta TEXT%s, UNIQUE (game, played_at, score))`,
			scoreColumn, extraColumn),
		"CREATE INDEX scores_game_score ON scores (game, score DESC)",
		insert)
}

const commonScore = "score INTEGER NOT NULL"

// Controle das colunas geradas: o mesmo DDL sem a coluna gerada é aceito.
func TestRestoreAcceptsScoresWithoutGeneratedColumn(t *testing.T) {
	acceptedInEveryState(t, func(testEnv env) string {
		return testEnv.generatedDatabase(commonScore, "", insertGame)
	})
}

// Coluna gerada some de pragma_table_info, mas o backup é recusado, seja ela uma
// coluna a mais ou uma das esperadas.
func TestRestoreRefusesGeneratedColumns(t *testing.T) {
	const withoutScore = `INSERT INTO scores (id, game, played_at) VALUES (7, 'snake', '2026-01-02T03:04:05.000Z')`
	for _, storage := range []struct {
		name   string
		hidden string // o que pragma_table_xinfo diz da coluna
	}{{"VIRTUAL", "2"}, {"STORED", "3"}} {
		for _, testCase := range []struct {
			name, column, score, extra, insert string
		}{
			{"extra", "extra", commonScore, ", extra INTEGER GENERATED ALWAYS AS (score * 2) " + storage.name, insertGame},
			{"score", "score", "score INTEGER GENERATED ALWAYS AS (500) " + storage.name, "", withoutScore},
		} {
			t.Run(storage.name+"/"+testCase.name, func(t *testing.T) {
				refusedInEveryState(t, func(testEnv env) string {
					database := testEnv.generatedDatabase(testCase.score, testCase.extra, testCase.insert)
					hidden := testEnv.probe(database,
						"SELECT name || ' ' || hidden FROM pragma_table_xinfo('scores') WHERE hidden <> 0")
					if !slices.Equal(hidden, []string{testCase.column + " " + storage.hidden}) {
						t.Fatalf("fixture: colunas geradas %q", hidden)
					}
					return database
				}, "scores")
			})
		}
	}
}

// Uma coluna comum a mais também é recusada: copiar só as esperadas perderia o
// que está nela sem avisar.
func TestRestoreRefusesExtraColumn(t *testing.T) {
	const insert = `INSERT INTO scores (id, game, score, played_at, extra)
		VALUES (7, 'snake', 500, '2026-01-02T03:04:05.000Z', 'dado')`
	refusedInEveryState(t, func(testEnv env) string {
		database := testEnv.generatedDatabase(commonScore, ", extra TEXT", insert)
		got := testEnv.probe(database, "SELECT extra FROM scores")
		if !slices.Equal(got, []string{"dado"}) {
			t.Fatalf("fixture: coluna extra %q", got)
		}
		return database
	}, "scores")
}

// plainDatabase tem scores sem restrições, com uma partida válida e as linhas de
// statements.
func (e env) plainDatabase(statements ...string) string {
	e.t.Helper()
	return e.backupDatabase(append([]string{"DROP TABLE scores", "CREATE TABLE scores " + plainScores, insertGame},
		statements...)...)
}

// Controle da linha inválida: a mesma tabela só com a linha válida é aceita.
func TestRestoreAcceptsPlainTableWithValidRows(t *testing.T) {
	acceptedInEveryState(t, func(testEnv env) string { return testEnv.plainDatabase() })
}

// Sobre banco ilegível ou mais novo, as restrições que faltam na tabela do
// backup não chegam ao banco instalado.
func TestRestoreSwapsInCanonicalSchema(t *testing.T) {
	for _, current := range []string{currentUnreadable, currentNewer} {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			opts := testEnv.prepare(current, testEnv.backupWith(testEnv.plainDatabase()))

			testEnv.restore(opts)

			testEnv.wantCanonical()
		})
	}
}

// Uma linha que o banco canônico não aceita, depois de uma válida, recusa o
// backup inteiro antes do passo que não se desfaz. Nada é descartado.
func TestRestoreRejectsBadRowBeforePointOfNoReturn(t *testing.T) {
	for _, testCase := range []struct{ name, insert, cause string }{
		{
			"game NULL",
			`INSERT INTO scores (id, score, played_at) VALUES (8, 1, '2026-01-02T03:04:06.000Z')`,
			"NOT NULL constraint failed: scores.game",
		},
		{
			"chave repetida",
			`INSERT INTO scores VALUES (8, 'snake', 500, '2026-01-02T03:04:05.000Z', 99, 'outra')`,
			"UNIQUE constraint failed: scores.game, scores.played_at, scores.score",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			refusedInEveryState(t, func(testEnv env) string {
				database := testEnv.plainDatabase(testCase.insert)
				if rows := testEnv.probe(database, dumpRows); len(rows) != 2 {
					t.Fatalf("fixture: %q", rows)
				}
				return database
			}, testCase.cause)
		})
	}
}

// Objetos a mais no backup são aceitos, mas não chegam ao banco do usuário.
func TestRestoreDropsForeignObjects(t *testing.T) {
	statements := []string{
		insertGame,
		"CREATE TABLE intrusa (x)",
		"CREATE VIEW espia AS SELECT * FROM scores",
		"CREATE INDEX intruso ON scores (meta)",
		"CREATE TRIGGER trava BEFORE INSERT ON scores BEGIN SELECT RAISE(ABORT, 'travado'); END",
	}
	for _, current := range currentStates {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			database := testEnv.backupDatabase(statements...)
			opts := testEnv.prepare(current, testEnv.backupWith(database))
			want := []int{500}
			if current == currentMerged {
				want = []int{500, 20, 10}
			}

			testEnv.restore(opts)

			testEnv.wantCanonical()
			testEnv.wantScores("partidas do backup", want...)
			store, err := score.Open(testEnv.db)
			testEnv.must(err)
			defer func() { testEnv.must(store.Close()) }()
			if _, err := store.Record("snake", 1, 1, nil); err != nil {
				t.Errorf("o banco restaurado não aceita gravação: %v", err)
			}
		})
	}
}

// typedRows são partidas com NULL, texto vazio, zero, negativo e um id (1) que o
// banco atual também usa.
const typedRows = `INSERT INTO scores VALUES
	(1, 'snake', 777, '2026-03-01T00:00:00.000Z', NULL, NULL),
	(7, 'snake', 500, '2026-01-02T03:04:05.000Z', 10, NULL),
	(41, 'typer', 90, '2026-02-03T04:05:06.007Z', NULL, '{"mode":"words"}'),
	(42, 'typer', -3, '2026-02-03T04:05:07.000Z', 0, '')`

// Substituir ou criar o banco mantém os id, os valores, os tipos e os NULL.
func TestRestoreKeepsRowsExactly(t *testing.T) {
	for _, current := range []string{currentReplaced, currentUnreadable, currentNewer, currentMissing} {
		t.Run(current, func(t *testing.T) {
			testEnv, _ := standard(t)
			database := testEnv.backupDatabase(typedRows)
			want := testEnv.probe(database, dumpRows)
			opts := testEnv.prepare(current, testEnv.backupWith(database))

			testEnv.restore(opts)

			if got := testEnv.query(testEnv.db, dumpRows); !slices.Equal(got, want) {
				t.Errorf("partidas: %q, esperava %q", got, want)
			}
		})
	}
}

// Na junção, o banco atual não muda nenhuma linha, e as do backup chegam com os
// mesmos valores e um id local. A que repete a chave de negócio não duplica.
func TestRestoreMergeKeepsRowsExactly(t *testing.T) {
	const localRows = `INSERT INTO scores VALUES
		(1, 'snake', 10, '2026-01-01T00:00:00.000Z', NULL, 'local'),
		(2, 'snake', 20, '2026-01-01T00:00:01.000Z', 5, NULL)`
	const duplicate = `INSERT INTO scores VALUES (99, 'snake', 20, '2026-01-01T00:00:01.000Z', 8, 'do backup')`
	t.Run(currentMerged, func(t *testing.T) {
		testEnv, _ := standard(t)
		testEnv.exec(testEnv.db, "DELETE FROM scores", localRows)
		local := testEnv.query(testEnv.db, dumpRows)
		localGames := testEnv.query(testEnv.db, dumpGames)
		incoming := testEnv.probe(testEnv.backupDatabase(typedRows), dumpGames)
		database := testEnv.backupDatabase(typedRows, duplicate)

		testEnv.restore(testEnv.prepare(currentMerged, testEnv.backupWith(database)))

		if got := testEnv.query(testEnv.db, dumpRows+" LIMIT 2"); !slices.Equal(got, local) {
			t.Errorf("partidas locais: %q, eram %q", got, local)
		}
		want := slices.Sorted(slices.Values(append(localGames, incoming...)))
		if got := slices.Sorted(slices.Values(testEnv.query(testEnv.db, dumpGames))); !slices.Equal(got, want) {
			t.Errorf("partidas juntadas: %q, esperava %q", got, want)
		}
	})
	t.Run(currentMergedMissing, func(t *testing.T) {
		testEnv, _ := standard(t)
		database := testEnv.backupDatabase(typedRows)
		want := testEnv.probe(database, dumpGames)

		testEnv.restore(testEnv.prepare(currentMergedMissing, testEnv.backupWith(database)))

		if got := testEnv.query(testEnv.db, dumpGames); !slices.Equal(got, want) {
			t.Errorf("partidas: %q, esperava %q", got, want)
		}
	})
}

// Uma falha depois do passo que não se desfaz precisa deixar uma cópia da qual
// se recuperam as partidas que só estavam no -wal.
func TestRestoreBakRecoversAfterFailedSwap(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignora a permissão do diretório")
	}
	testEnv, file := standard(t)
	opts := testEnv.prepare(currentNewer, file)
	testEnv.play(currentNewer)
	want := testEnv.query(testEnv.db, dumpRows)
	dir := filepath.Dir(testEnv.db)
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	opts.onNoReturn = func() { testEnv.must(os.Chmod(dir, 0o500)) } // a troca falha

	_, err := Restore(t.Context(), opts)

	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("esperava falha de permissão: %v", err)
	}
	baks := testEnv.glob(testEnv.db + ".bak-*") // o .bak e o .bak-wal
	if len(baks) != 2 {
		t.Fatalf(".bak: %v", baks)
	}
	contains(t, err.Error(), "banco atual salvo em "+baks[0], "erro")
	recovered := filepath.Join(t.TempDir(), "recuperado.db")
	testEnv.write(recovered, testEnv.read(baks[0]))
	testEnv.write(recovered+"-wal", testEnv.read(baks[1]))
	if got := testEnv.query(recovered, dumpRows); !slices.Equal(got, want) {
		t.Errorf("recuperado: %q, esperava %q", got, want)
	}
}
