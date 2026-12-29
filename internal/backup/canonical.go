package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/hatus/games-cli/internal/score"
)

// O restore nunca usa o banco que veio no backup: as partidas são copiadas para
// um banco criado aqui, e nenhum outro objeto do arquivo recebido vai junto.

// inexactValue devolve a primeira coluna cujo valor não chegou igual à cópia. A
// origem é b.scores (s), que pode ter outros tipos, e o destino é main.scores
// (d). Pontos e duração precisam virar inteiros, e um texto só vale se é a
// escrita exata do número: "42" passa; "0042", "1.5" e "abc", não. O CAST para
// BLOB compara byte a byte, sem a conversão de tipo que o SQLite faria.
const inexactValue = `SELECT CASE
	WHEN typeof(s.id) <> 'integer' THEN 'id'
	WHEN typeof(d.score) <> 'integer'
		OR typeof(s.score) = 'text' AND CAST(s.score AS BLOB) <> CAST(d.score AS BLOB) THEN 'score'
	WHEN s.duration_s IS NOT NULL AND (typeof(d.duration_s) <> 'integer'
		OR typeof(s.duration_s) = 'text' AND CAST(s.duration_s AS BLOB) <> CAST(d.duration_s AS BLOB)) THEN 'duration_s'
	WHEN typeof(s.game) <> typeof(d.game) OR CAST(s.game AS BLOB) IS NOT CAST(d.game AS BLOB) THEN 'game'
	WHEN typeof(s.played_at) <> typeof(d.played_at)
		OR CAST(s.played_at AS BLOB) IS NOT CAST(d.played_at AS BLOB) THEN 'played_at'
	WHEN typeof(s.meta) <> typeof(d.meta) OR CAST(s.meta AS BLOB) IS NOT CAST(d.meta AS BLOB) THEN 'meta'
END AS inexact
FROM b.scores s LEFT JOIN main.scores d ON d.id = s.id
WHERE inexact IS NOT NULL LIMIT 1`

// As conferências de esquema usam PRAGMA direto em main: na forma de tabela
// (pragma_table_list), uma tabela do backup com o mesmo nome responderia no
// lugar do SQLite.

// scoresKind diz o que scores é no banco: "table", "view", "virtual"... ou vazio
// se não existe. Os nomes no SQLite não distinguem maiúsculas.
func scoresKind(ctx context.Context, db *sql.DB) (string, error) {
	var (
		kind   string
		unused any
	)
	err := db.QueryRowContext(ctx, "PRAGMA main.table_list('scores')").
		Scan(&unused, &unused, &kind, &unused, &unused, &unused)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return kind, err
}

// checkEncoding recusa um banco em UTF-16, que o SQLite não anexa a um UTF-8.
func checkEncoding(ctx context.Context, db *sql.DB) error {
	var encoding string
	if err := db.QueryRowContext(ctx, "PRAGMA main.encoding").Scan(&encoding); err != nil {
		return fmt.Errorf("ler a codificação do banco do backup: %w", err)
	}
	if encoding != "UTF-8" {
		return fmt.Errorf("backup recusado: banco em %s; o games-cli só aceita UTF-8", encoding)
	}
	return nil
}

func refusedKind(kind string) error {
	return fmt.Errorf("backup recusado: scores precisa ser uma tabela comum (veio %q)", kind)
}

// checkScores exige a tabela scores com exatamente as colunas do games-cli,
// nenhuma delas gerada ou oculta.
func checkScores(ctx context.Context, db *sql.DB) error {
	kind, err := scoresKind(ctx, db)
	if err != nil {
		return err
	}
	if kind == "" {
		return errors.New("backup recusado: falta a tabela scores")
	}
	if kind != "table" {
		return refusedKind(kind)
	}
	found, err := scoresColumns(ctx, db)
	if err != nil {
		return err
	}
	want := strings.Split("id, "+columns, ", ")
	slices.Sort(want)
	slices.Sort(found)
	if !slices.Equal(found, want) {
		return fmt.Errorf("backup recusado: colunas inesperadas em scores (%s)", strings.Join(found, ", "))
	}
	return nil
}

// scoresColumns devolve os nomes das colunas de scores, em minúsculas, e recusa
// uma coluna gerada ou oculta.
func scoresColumns(ctx context.Context, db *sql.DB) ([]string, error) {
	// table_xinfo, e não table_info, que omite as colunas geradas
	rows, err := db.QueryContext(ctx, "PRAGMA main.table_xinfo('scores')")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var found []string
	for rows.Next() {
		var (
			name   string
			hidden int
			unused any
		)
		// cid, name, type, notnull, dflt_value, pk, hidden
		if err := rows.Scan(&unused, &name, &unused, &unused, &unused, &unused, &hidden); err != nil {
			return nil, err
		}
		name = strings.Map(lowerASCII, name)
		if hidden != 0 {
			return nil, fmt.Errorf("backup recusado: a coluna %q de scores é gerada ou oculta", name)
		}
		found = append(found, name)
	}
	return found, rows.Err()
}

// lowerASCII é a comparação de nomes do SQLite, que só iguala letras ASCII: o
// strings.ToLower também levaria "İd" a "id".
func lowerASCII(letter rune) rune {
	if letter >= 'A' && letter <= 'Z' {
		return letter - 'A' + 'a'
	}
	return letter
}

// buildCanonical cria em destination um banco novo com as partidas de source. Ao
// voltar sem erro, ele está fechado e completo no arquivo principal: a troca de
// arquivo não leva o -wal.
func buildCanonical(ctx context.Context, source, destination string) (err error) {
	// o SQLite dá ao -wal e ao -shm o modo do arquivo principal
	if err := reservePrivate(destination); err != nil {
		return err
	}
	store, err := score.Open(destination)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	db := store.DB()
	if err := attach(ctx, db, source); err != nil {
		return err
	}
	if err := copyRows(ctx, db); err != nil {
		return err
	}
	return checkpoint(ctx, db)
}

// copyRows copia todas as partidas de b para main, ou nenhuma: uma linha que o
// banco novo não aceita, ou que mudaria de valor, recusa o backup inteiro.
func copyRows(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx,
		"INSERT INTO main.scores (id, "+columns+") SELECT id, "+columns+" FROM b.scores ORDER BY id")
	if isBadRow(err) {
		return fmt.Errorf("backup recusado: partida inválida em scores: %w", err)
	}
	if err != nil {
		return fmt.Errorf("copiar as partidas do backup: %w", err)
	}
	var column string
	switch err := db.QueryRowContext(ctx, inexactValue).Scan(&column); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("conferir as partidas do backup: %w", err)
	default:
		return fmt.Errorf("backup recusado: valor incompatível na coluna %s de scores", column)
	}
}

// isBadRow separa o defeito dos dados das falhas de disco ou de memória.
func isBadRow(err error) bool {
	sqliteErr, ok := errors.AsType[*sqlite.Error](err)
	if !ok {
		return false
	}
	code := sqliteErr.Code() & 0xff // o código primário, sem a extensão
	return code == sqlite3.SQLITE_CONSTRAINT || code == sqlite3.SQLITE_MISMATCH
}

// checkpoint leva o -wal para o arquivo principal. O Close também tenta, mas não
// avisa se não conseguir.
func checkpoint(ctx context.Context, db *sql.DB) error {
	var busy, logged, moved int
	err := db.QueryRowContext(ctx, "PRAGMA main.wal_checkpoint(TRUNCATE)").Scan(&busy, &logged, &moved)
	if err == nil && busy != 0 {
		err = errors.New("o banco temporário está em uso")
	}
	if err != nil {
		return fmt.Errorf("gravar o banco temporário: %w", err)
	}
	return nil
}
