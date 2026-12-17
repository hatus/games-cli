package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hatus/games-cli/internal/score"
)

// checkDB valida o banco extraído e o migra se for de uma versão anterior.
func checkDB(ctx context.Context, file string) (report []string, err error) {
	corrupt := func(why any) error { return fmt.Errorf("backup recusado: banco corrompido (%v)", why) }
	db, err := score.OpenDB(file)
	if err != nil {
		return nil, corrupt(err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	var check string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&check); err != nil {
		return nil, corrupt(err)
	}
	if check != "ok" {
		return nil, corrupt(check)
	}
	version, err := score.Version(ctx, db)
	if err != nil {
		return nil, corrupt(err)
	}
	if version > score.SchemaVersion() {
		return nil, fmt.Errorf("backup de versão mais nova (banco %d, games-cli %d); atualize o games-cli",
			version, score.SchemaVersion())
	}
	if version < score.SchemaVersion() {
		if err := score.Migrate(ctx, db); err != nil {
			return nil, err
		}
		report = []string{fmt.Sprintf("banco do backup migrado da versão %d para %d", version, score.SchemaVersion())}
	}
	return report, nil
}

// Restore restaura o backup e devolve o relatório, uma linha por item.
func Restore(ctx context.Context, opts Options) ([]string, error) {
	if info, err := os.Stat(opts.File); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("não existe: %s", opts.File)
	}
	tmp, err := os.MkdirTemp("", "games-cli-restore.*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	report, err := unpack(ctx, opts.File, tmp)
	if err != nil {
		return nil, err
	}

	timestamp := stamp()
	restoreDB := replaceDB
	if opts.Merge {
		restoreDB = mergeDB
	}
	lines, err := restoreDB(ctx, opts, filepath.Join(tmp, database), timestamp)
	if err != nil {
		if len(lines) > 0 { // parou depois do passo que não se desfaz: diz onde ficou o .bak
			return nil, failedAfter(append(report, lines...), err)
		}
		return nil, err
	}
	report = append(report, lines...)

	// o banco já mudou: se a config falhar, o erro leva junto o relatório (onde
	// ficou o .bak), senão só apareceria a falha do .yaml
	lines, err = restoreYAML(filepath.Join(tmp, confDir), opts.Conf, opts.Force, timestamp)
	if err != nil {
		return nil, failedAfter(append(report, lines...), err)
	}
	return append(report, lines...), nil
}

// unpack extrai o backup em dir e confere se dá para restaurá-lo; nada fora de
// dir muda. Devolve o que o relatório precisa dizer sobre o banco do backup.
func unpack(ctx context.Context, file, dir string) ([]string, error) {
	if err := extract(file, dir, maxExtracted); err != nil {
		return nil, err
	}
	for _, name := range []string{manifest, database} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("backup recusado: falta %s", name)
		}
	}
	if err := checkManifest(filepath.Join(dir, manifest)); err != nil {
		return nil, err
	}
	report, err := checkDB(ctx, filepath.Join(dir, database))
	if err != nil {
		return nil, interrupted(ctx, err)
	}
	return report, nil
}

// failedAfter põe o relatório do que já foi feito na frente do erro.
func failedAfter(report []string, err error) error {
	return fmt.Errorf("%s\n%w", strings.Join(report, "\n"), err)
}

// saveCurrent copia o banco aberto para .bak-<ts> e devolve o nome da cópia.
func saveCurrent(ctx context.Context, db *sql.DB, file, timestamp string) (string, error) {
	// cria o .bak antes, vazio (o VACUUM INTO aceita): o nome fica reservado e,
	// se o VACUUM falhar ou for interrompido, o arquivo apagado é nosso
	var (
		bak      string
		reserved *os.File
		err      error
	)
	for { // ErrExist: outra execução pegou o nome entre o freeName e o OpenFile
		bak = freeName(file + ".bak-" + timestamp)
		reserved, err = os.OpenFile(bak, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	if err := reserved.Close(); err != nil {
		return "", errors.Join(err, os.Remove(bak))
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", bak); err != nil {
		return "", errors.Join(interrupted(ctx, err), os.Remove(bak))
	}
	return bak, nil
}

// discard apaga o .bak (e o -wal dele) de uma operação que parou antes do passo
// que não se desfaz: o banco não mudou e a cópia não serve para nada.
func discard(err error, bak string) error {
	if bak != "" {
		_ = os.Remove(bak)
		_ = os.Remove(bak + "-wal")
	}
	return err
}

// kept é a linha do relatório com o .bak de uma operação que falhou depois do
// passo que não se desfaz; antes dele, o discard já apagou a cópia.
func kept(bak string) []string {
	if bak == "" || !exists(bak) {
		return nil
	}
	return []string{"banco atual salvo em " + bak}
}

// saveRaw copia um banco que não abre para base (ou base-2...) e devolve o nome
// da cópia. Leva o -wal: com outra conexão aberta, as últimas partidas ainda
// estão nele. Se a cópia falha, apaga o que criou, para não sobrar um .bak pela
// metade.
func saveRaw(file, base string) (string, error) {
	bak, err := copyToFree(file, base)
	if err != nil {
		return "", err
	}
	if err := copyFile(file+"-wal", bak+"-wal"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(bak)
		_ = os.Remove(bak + "-wal")
		return "", err
	}
	return bak, nil
}

// attach liga o banco de path à conexão, com o nome b.
func attach(ctx context.Context, db *sql.DB, path string) error {
	_, err := db.ExecContext(ctx, "ATTACH DATABASE ? AS b", path)
	return interrupted(ctx, err)
}

// mergeDB junta as partidas de source às do banco atual.
func mergeDB(ctx context.Context, opts Options, source, timestamp string) ([]string, error) {
	file := opts.dbPath()
	_, statErr := os.Stat(file) // antes do Open, que cria o banco
	store, err := score.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = store.Close() }()
	db := store.DB()
	bak := "" // sem banco antes do restore, não há o que guardar
	if !errors.Is(statErr, fs.ErrNotExist) {
		if bak, err = saveCurrent(ctx, db, file, timestamp); err != nil {
			return nil, err
		}
	}
	if err := attach(ctx, db, source); err != nil {
		return nil, discard(err, bak)
	}
	ctx, err = opts.noReturn(ctx)
	if err != nil {
		return nil, discard(err, bak)
	}
	result, err := db.ExecContext(ctx,
		"INSERT OR IGNORE INTO main.scores ("+columns+") SELECT "+columns+" FROM b.scores")
	if err != nil {
		return kept(bak), err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return kept(bak), err
	}
	report := []string{fmt.Sprintf("partidas juntadas: %d nova(s)", added)}
	if bak != "" {
		report = slices.Insert(report, 0, "banco atual salvo em "+bak)
	}
	return report, nil
}

// replaceDB deixa o banco atual igual a source.
func replaceDB(ctx context.Context, opts Options, source, timestamp string) ([]string, error) {
	file := opts.dbPath()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	_, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return createDB(ctx, opts, source, file)
	}
	var report []string
	bak := "" // a cópia do banco ilegível, se havia um
	if err == nil {
		store, openErr := opts.openCurrent(file)
		if openErr != nil && !score.Unreadable(openErr) {
			return nil, openErr // travado, sem permissão, disco: nada diz sobre o conteúdo
		}
		if openErr == nil {
			defer func() { _ = store.Close() }()
			saved, err := saveCurrent(ctx, store.DB(), file, timestamp)
			if err != nil {
				return nil, err
			}
			if err := replaceRows(ctx, opts, store.DB(), source, saved); err != nil {
				return kept(saved), fmt.Errorf("restaurar o banco: %w", err)
			}
			return []string{"banco atual salvo em " + saved, "banco restaurado em " + file}, nil
		}
		// banco atual ilegível (ou de versão mais nova): guarda o arquivo como está
		if bak, err = saveRaw(file, file+".bak-"+timestamp); err != nil {
			return nil, err
		}
		report = append(report, "banco atual salvo em "+bak)
	}
	// banco ilegível (nenhum jogo o tem aberto): troca o arquivo inteiro
	if err := swapFile(ctx, opts, source, file, bak); err != nil {
		return kept(bak), err
	}
	return append(report, "banco restaurado em "+file), nil
}

// createDB cria o banco pelo SQLite e põe nele as partidas de source. Um jogo
// que o crie ao mesmo tempo abre o mesmo arquivo; um rename o trocaria por baixo
// do jogo, e as partidas dele se perderiam.
func createDB(ctx context.Context, opts Options, source, file string) ([]string, error) {
	store, err := score.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = store.Close() }()
	if err := replaceRows(ctx, opts, store.DB(), source, ""); err != nil {
		return nil, fmt.Errorf("restaurar o banco: %w", err)
	}
	return []string{"banco restaurado em " + file}, nil
}

// replaceRows troca as partidas no mesmo arquivo: quem está com o banco aberto
// passa a gravar no banco restaurado, e não num arquivo trocado por rename. bak,
// a cópia do banco atual, recebe na transação da troca as partidas gravadas
// depois da cópia, e é apagado se a troca parar antes do passo que não se
// desfaz.
func replaceRows(ctx context.Context, opts Options, db *sql.DB, source, bak string) error {
	if err := attach(ctx, db, source); err != nil {
		return discard(err, bak)
	}
	statements, err := rowStatements(ctx, db, bak)
	if err != nil {
		return discard(interrupted(ctx, err), bak)
	}
	ctx, err = opts.noReturn(ctx)
	if err != nil {
		return discard(err, bak)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // sem efeito depois do Commit
	if bak == "" {
		if err := ensureNoGames(ctx, tx); err != nil {
			return err
		}
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// rowStatements são os comandos que trocam as partidas do banco pelas do backup.
// Com bak, anexa a cópia para ela receber o que for gravado nesse meio tempo.
func rowStatements(ctx context.Context, db *sql.DB, bak string) ([]string, error) {
	statements := []string{
		"DELETE FROM main.scores",
		"INSERT INTO main.scores (id, " + columns + ") SELECT id, " + columns + " FROM b.scores",
	}
	if bak == "" {
		return statements, nil
	}
	// o ATTACH não vale dentro de uma transação
	if _, err := db.ExecContext(ctx, "ATTACH DATABASE ? AS k", bak); err != nil {
		return nil, err
	}
	// sob o lock do DELETE: um jogo pode ter gravado depois do VACUUM INTO
	keepLateGames := "INSERT OR IGNORE INTO k.scores (id, " + columns + ") SELECT id, " + columns + " FROM main.scores"
	return slices.Insert(statements, 0, keepLateGames), nil
}

// ensureNoGames protege um banco criado pelo createDB: uma partida nele é de um
// jogo que o abriu durante o restore, e o DELETE a apagaria sem .bak. Rodar de
// novo encontra o banco e guarda o .bak.
func ensureNoGames(ctx context.Context, tx *sql.Tx) error {
	var rows int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM main.scores").Scan(&rows); err != nil {
		return err
	}
	if rows > 0 {
		return errors.New("um jogo gravou partidas no banco durante o restore; rode o restore de novo")
	}
	return nil
}

// swapFile troca file por uma cópia de source. bak, a cópia do banco anterior
// (vazio se não havia um), é apagado se a troca parar antes do passo que não se
// desfaz.
func swapFile(ctx context.Context, opts Options, source, file, bak string) error {
	part := fmt.Sprintf("%s.restore-%d", file, os.Getpid())
	defer func() { _ = os.Remove(part) }() // cópia pela metade
	if err := copyFile(source, part); err != nil {
		return discard(fmt.Errorf("copiar banco: %w", err), bak)
	}
	if _, err := opts.noReturn(ctx); err != nil {
		return discard(err, bak)
	}
	// sobras do WAL do banco antigo não valem para o novo
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(file + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Rename(part, file)
}
