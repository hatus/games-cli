// Package backup é o `games backup` e o `games restore`, para trocar de máquina.
//
// O arquivo é um .tar.gz com manifest.json (formato, created_at, user_version),
// scores.db (cópia consistente, por VACUUM INTO) e conf/*.yaml.
//
// O restore recusa qualquer entrada fora dessa lista, ou que não seja arquivo
// comum ou diretório, o que cobre caminho absoluto, `..` e symlink. Depois
// confere o integrity_check e o user_version: recusa um backup de versão mais
// nova e migra um mais antigo.
//
// O banco atual é copiado para scores.db.bak-<ts> e recebe as partidas do backup
// no mesmo arquivo, numa transação: uma partida aberta em outro terminal
// continua valendo. Sem banco, o SQLite cria um, que recebe as partidas do
// mesmo jeito, sem .bak. Com banco ilegível, a troca é um rename no mesmo
// diretório.
// Com Merge as partidas se somam às atuais. Os .yaml só são restaurados onde não
// existem, ou com Force, que antes salva um .bak.
//
// Cancelar o contexto interrompe a operação e apaga os temporários. Depois do
// passo que não se desfaz no restore (mexer no banco) o cancelamento é
// ignorado, para o relatório dizer onde ficou o .bak.
package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hatus/games-cli/internal/score"
)

const (
	format   = 1
	app      = "games-cli"
	manifest = "manifest.json"
	database = "scores.db"
	confDir  = "conf"
	columns  = "game, score, played_at, duration_s, meta" // as de scores, sem o id
)

var (
	yamlName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.yaml$`)

	errInterrupted = errors.New("interrompido")
)

// Options é o que o backup e o restore precisam saber.
type Options struct {
	Conf  string // diretório da config; vazio, o Create não leva .yaml e o Restore falha se o backup tiver algum
	DB    string // caminho do banco; vazio é score.DefaultPath()
	File  string // o .tar.gz; vazio, só no Create, gera um nome com a data
	Merge bool   // só no Restore: soma as partidas às atuais
	Force bool   // só no Restore: sobrescreve .yaml existentes

	onNoReturn func()                                  // testes: chamado no começo do passo que não se desfaz
	open       func(path string) (*score.Store, error) // testes: no lugar de score.Open ao abrir o banco atual no restore
}

// openCurrent abre o banco atual do restore.
func (o Options) openCurrent(path string) (*score.Store, error) {
	if o.open != nil {
		return o.open(path)
	}
	return score.Open(path)
}

func (o Options) dbPath() string {
	if o.DB != "" {
		return o.DB
	}
	return score.DefaultPath()
}

// noReturn devolve o contexto do passo que não se desfaz, imune a cancelamento.
func (o Options) noReturn(ctx context.Context) (context.Context, error) {
	if ctx.Err() != nil {
		return nil, errInterrupted
	}
	if o.onNoReturn != nil {
		o.onNoReturn()
	}
	return context.WithoutCancel(ctx), nil
}

// interrupted troca um erro causado pelo cancelamento por "interrompido". Só
// serve antes do passo que não se desfaz.
func interrupted(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return errInterrupted
	}
	return err
}

func stamp() string { return time.Now().Format("20060102-150405") }

// exists vale também para um symlink quebrado.
func exists(name string) bool {
	_, err := os.Lstat(name)
	return err == nil
}

// freeName devolve base, ou base-2, base-3... o primeiro que não existe.
func freeName(base string) string {
	name := base
	for i := 2; exists(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	return writeFrom(dst, in)
}

func writeFrom(dst string, r io.Reader) error {
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	return errors.Join(err, out.Close())
}

// copyToFree copia src para base, ou base-2, base-3..., e devolve o nome. O
// nome é reservado com O_EXCL: duas execuções no mesmo segundo não gravam no
// mesmo arquivo. Se a cópia falha, apaga o que criou.
func copyToFree(src, base string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = in.Close() }()
	var out *os.File
	for { // ErrExist: outra execução pegou o nome entre o freeName e o OpenFile
		out, err = os.OpenFile(freeName(base), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		_ = os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}

// yamlFiles são os nomes dos .yaml de config em dir; symlinks ficam de fora.
func yamlFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir) // já vem em ordem alfabética
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && yamlName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, err
}

type entry struct {
	name string
	data []byte // nil num diretório
}

// Create gera o backup e devolve o caminho do arquivo.
func Create(ctx context.Context, o Options) (created string, err error) {
	defer func() { err = interrupted(ctx, err) }()
	file := o.File
	if file == "" {
		file = "games-cli-backup-" + stamp() + ".tar.gz"
	}
	// reserva o nome com O_EXCL: outra execução que escolha o mesmo arquivo
	// recebe "já existe", em vez de o rename lá embaixo sobrescrever o dela
	reserved, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("já existe: %s", file)
	}
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil { // falhou ou foi interrompido: o nome reservado é nosso
			_ = os.Remove(file)
		}
	}()
	if err := reserved.Close(); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "games-cli-backup.*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	snapshot := filepath.Join(tmp, database)
	version, err := snapshotDB(ctx, o.dbPath(), snapshot)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(snapshot)
	if err != nil {
		return "", err
	}
	entries := []entry{{database, data}, {confDir + "/", nil}}
	files := []string{}
	if o.Conf != "" {
		names, err := yamlFiles(o.Conf)
		if err != nil {
			return "", err
		}
		for _, name := range names {
			content, err := os.ReadFile(filepath.Join(o.Conf, name))
			if err != nil {
				return "", err
			}
			entries = append(entries, entry{confDir + "/" + name, content})
			files = append(files, confDir+"/"+name)
		}
	}
	info, err := json.MarshalIndent(map[string]any{
		"app": app, "format": format, "user_version": version,
		"created_at": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"files":      append(files, database),
	}, "", "  ")
	if err != nil {
		return "", err
	}
	entries = slices.Insert(entries, 0, entry{manifest, info})

	// escreve ao lado e renomeia: um backup interrompido não fica pela metade
	part := fmt.Sprintf("%s.part-%d", file, os.Getpid())
	defer func() { _ = os.Remove(part) }() // depois do rename não existe mais
	if err := writeArchive(part, entries); err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", errInterrupted
	}
	return file, os.Rename(part, file)
}

// snapshotDB copia o banco para dst e devolve a versão do schema.
func snapshotDB(ctx context.Context, db, dst string) (int, error) {
	store, err := score.Open(db)
	if err != nil {
		return 0, err
	}
	defer func() { _ = store.Close() }()
	version, err := score.Version(ctx, store.DB())
	if err != nil {
		return 0, err
	}
	_, err = store.DB().ExecContext(ctx, "VACUUM INTO ?", dst)
	return version, err
}

func writeArchive(file string, entries []entry) (err error) {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	defer func() { err = errors.Join(err, tw.Close(), gz.Close(), f.Close()) }()
	now := time.Now()
	for _, e := range entries {
		header := &tar.Header{Name: e.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e.data)), ModTime: now}
		if e.data == nil {
			header.Typeflag, header.Mode = tar.TypeDir, 0o755
		}
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if _, err := io.Copy(tw, bytes.NewReader(e.data)); err != nil {
			return err
		}
	}
	return nil
}

// extract confere cada entrada antes de gravá-la em dir.
func extract(file, dir string, limit int64) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("backup recusado: %w", err)
	}
	if err := os.Mkdir(filepath.Join(dir, confDir), 0o700); err != nil {
		return err
	}
	// o gzip comprime zeros mil vezes: um arquivo pequeno poderia encher o disco
	unzipped := &capped{r: gz, limit: limit, left: limit}
	tr := tar.NewReader(unzipped)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			// o tar acaba antes do gzip: só lendo até o fim o CRC é conferido
			if _, err := io.Copy(io.Discard, unzipped); err != nil {
				return fmt.Errorf("backup recusado: %w", err)
			}
			return nil
		}
		// ErrInsecurePath vem com o header: a conferência abaixo dá a mensagem
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return fmt.Errorf("backup recusado: %w", err)
		}
		name := header.Name
		if strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
			return fmt.Errorf("backup recusado: entrada insegura '%s'", name)
		}
		// o tar do macOS grava os atributos estendidos em entradas "._nome"
		if strings.HasPrefix(path.Base(name), "._") {
			continue
		}
		clean := strings.TrimPrefix(name, "./")
		if !expected(clean) {
			return fmt.Errorf("backup recusado: entrada inesperada '%s'", name)
		}
		switch header.Typeflag {
		case tar.TypeDir:
		case tar.TypeReg: // um nome repetido sobrescreve: um backup antigo repete
			if c := path.Clean(clean); c == "." || c == confDir { // nomes de diretório
				return fmt.Errorf("backup recusado: entrada inesperada '%s'", name)
			}
			if err := writeFrom(filepath.Join(dir, clean), damaged{tr}); err != nil {
				return err
			}
		default:
			return fmt.Errorf("backup recusado: '%s' não é arquivo comum", name)
		}
	}
}

// maxExtracted é o que um backup pode ter depois de descompactado, em bytes. Um
// banco de recordes de verdade fica longe disso.
const maxExtracted = 1 << 30

// capped lê de r até limit bytes; passando disso, falha. left é o que resta.
type capped struct {
	r           io.Reader
	limit, left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, c.tooBig()
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return n + int(c.left), c.tooBig() // entrega só o que cabe no limite
	}
	return n, err
}

func (c *capped) tooBig() error {
	return fmt.Errorf("descompactado passa do limite de %d bytes", c.limit)
}

// damaged marca os erros de leitura do arquivo (truncado, gzip corrompido) como
// defeito do backup; os de gravação no disco seguem como vieram.
type damaged struct{ r io.Reader }

func (d damaged) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("backup recusado: %w", err)
	}
	return n, err
}

func expected(name string) bool {
	switch name {
	case manifest, database, confDir, confDir + "/", "", ".":
		return true
	}
	yaml, ok := strings.CutPrefix(name, confDir+"/")
	return ok && yamlName.MatchString(yaml)
}

func checkManifest(file string) error {
	var m struct {
		App    string
		Format int
	}
	data, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err != nil || m.App != app {
		return errors.New("backup recusado: manifest.json inválido")
	}
	if m.Format > format {
		return fmt.Errorf("backup de formato mais novo (%d); atualize o games-cli", m.Format)
	}
	return nil
}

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
func Restore(ctx context.Context, o Options) ([]string, error) {
	if info, err := os.Stat(o.File); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("não existe: %s", o.File)
	}
	tmp, err := os.MkdirTemp("", "games-cli-restore.*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := extract(o.File, tmp, maxExtracted); err != nil {
		return nil, err
	}
	for _, name := range []string{manifest, database} {
		if info, err := os.Lstat(filepath.Join(tmp, name)); err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("backup recusado: falta %s", name)
		}
	}
	if err := checkManifest(filepath.Join(tmp, manifest)); err != nil {
		return nil, err
	}
	source := filepath.Join(tmp, database)
	report, err := checkDB(ctx, source)
	if err != nil {
		return nil, interrupted(ctx, err)
	}

	ts := stamp()
	restoreDB := replaceDB
	if o.Merge {
		restoreDB = mergeDB
	}
	lines, err := restoreDB(ctx, o, source, ts)
	if err != nil {
		if len(lines) > 0 { // parou depois do passo que não se desfaz: diz onde ficou o .bak
			return nil, fmt.Errorf("%s\n%w", strings.Join(append(report, lines...), "\n"), err)
		}
		return nil, err
	}
	report = append(report, lines...)

	// o banco já mudou: se a config falhar, o erro leva junto o relatório (onde
	// ficou o .bak), senão só apareceria a falha do .yaml
	lines, err = restoreYAML(filepath.Join(tmp, confDir), o.Conf, o.Force, ts)
	if err != nil {
		return nil, fmt.Errorf("%s\n%w", strings.Join(append(report, lines...), "\n"), err)
	}
	return append(report, lines...), nil
}

// saveCurrent copia o banco aberto para .bak-<ts> e devolve o nome da cópia.
func saveCurrent(ctx context.Context, db *sql.DB, file, ts string) (string, error) {
	// cria o .bak antes, vazio (o VACUUM INTO aceita): o nome fica reservado e,
	// se o VACUUM falhar ou for interrompido, o arquivo apagado é nosso
	var (
		bak string
		f   *os.File
		err error
	)
	for { // ErrExist: outra execução pegou o nome entre o freeName e o OpenFile
		bak = freeName(file + ".bak-" + ts)
		f, err = os.OpenFile(bak, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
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
func mergeDB(ctx context.Context, o Options, source, ts string) ([]string, error) {
	file := o.dbPath()
	_, statErr := os.Stat(file) // antes do Open, que cria o banco
	store, err := score.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = store.Close() }()
	db := store.DB()
	bak := "" // sem banco antes do restore, não há o que guardar
	if !errors.Is(statErr, fs.ErrNotExist) {
		if bak, err = saveCurrent(ctx, db, file, ts); err != nil {
			return nil, err
		}
	}
	if err := attach(ctx, db, source); err != nil {
		return nil, discard(err, bak)
	}
	ctx, err = o.noReturn(ctx)
	if err != nil {
		return nil, discard(err, bak)
	}
	result, err := db.ExecContext(ctx,
		"INSERT OR IGNORE INTO main.scores ("+columns+") SELECT "+columns+" FROM b.scores")
	if err != nil {
		return kept(bak), err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return kept(bak), err
	}
	report := []string{fmt.Sprintf("partidas juntadas: %d nova(s)", n)}
	if bak != "" {
		report = slices.Insert(report, 0, "banco atual salvo em "+bak)
	}
	return report, nil
}

// replaceDB deixa o banco atual igual a source.
func replaceDB(ctx context.Context, o Options, source, ts string) ([]string, error) {
	file := o.dbPath()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	_, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return createDB(ctx, o, source, file)
	}
	var report []string
	bak := "" // a cópia do banco ilegível, se havia um
	if err == nil {
		store, openErr := o.openCurrent(file)
		if openErr != nil && !score.Unreadable(openErr) {
			return nil, openErr // travado, sem permissão, disco: nada diz sobre o conteúdo
		}
		if openErr == nil {
			defer func() { _ = store.Close() }()
			saved, err := saveCurrent(ctx, store.DB(), file, ts)
			if err != nil {
				return nil, err
			}
			if err := replaceRows(ctx, o, store.DB(), source, saved); err != nil {
				return kept(saved), fmt.Errorf("restaurar o banco: %w", err)
			}
			return []string{"banco atual salvo em " + saved, "banco restaurado em " + file}, nil
		}
		// banco atual ilegível (ou de versão mais nova): guarda o arquivo como está
		if bak, err = saveRaw(file, file+".bak-"+ts); err != nil {
			return nil, err
		}
		report = append(report, "banco atual salvo em "+bak)
	}
	// banco ilegível (nenhum jogo o tem aberto): troca o arquivo inteiro
	if err := swapFile(ctx, o, source, file, bak); err != nil {
		return kept(bak), err
	}
	return append(report, "banco restaurado em "+file), nil
}

// createDB cria o banco pelo SQLite e põe nele as partidas de source. Um jogo
// que o crie ao mesmo tempo abre o mesmo arquivo; um rename o trocaria por baixo
// do jogo, e as partidas dele se perderiam.
func createDB(ctx context.Context, o Options, source, file string) ([]string, error) {
	store, err := score.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = store.Close() }()
	if err := replaceRows(ctx, o, store.DB(), source, ""); err != nil {
		return nil, fmt.Errorf("restaurar o banco: %w", err)
	}
	return []string{"banco restaurado em " + file}, nil
}

// replaceRows troca as partidas no mesmo arquivo: quem está com o banco aberto
// passa a gravar no banco restaurado, e não num arquivo trocado por rename. bak,
// a cópia do banco atual, recebe na transação da troca as partidas gravadas
// depois da cópia, e é apagado se a troca parar antes do passo que não se
// desfaz.
func replaceRows(ctx context.Context, o Options, db *sql.DB, source, bak string) error {
	if err := attach(ctx, db, source); err != nil {
		return discard(err, bak)
	}
	statements := []string{
		"DELETE FROM main.scores",
		"INSERT INTO main.scores (id, " + columns + ") SELECT id, " + columns + " FROM b.scores",
	}
	if bak != "" {
		// o ATTACH não vale dentro de uma transação
		if _, err := db.ExecContext(ctx, "ATTACH DATABASE ? AS k", bak); err != nil {
			return discard(interrupted(ctx, err), bak)
		}
		// sob o lock do DELETE: um jogo pode ter gravado depois do VACUUM INTO
		statements = slices.Insert(statements, 0,
			"INSERT OR IGNORE INTO k.scores (id, "+columns+") SELECT id, "+columns+" FROM main.scores")
	}
	ctx, err := o.noReturn(ctx)
	if err != nil {
		return discard(err, bak)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // sem efeito depois do Commit
	if bak == "" {
		// banco criado pelo createDB: uma partida nele é de um jogo que o abriu
		// durante o restore, e o DELETE a apagaria sem .bak. Rodar de novo encontra
		// o banco e guarda o .bak.
		var rows int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM main.scores").Scan(&rows); err != nil {
			return err
		}
		if rows > 0 {
			return errors.New("um jogo gravou partidas no banco durante o restore; rode o restore de novo")
		}
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// swapFile troca file por uma cópia de source. bak, a cópia do banco anterior
// (vazio se não havia um), é apagado se a troca parar antes do passo que não se
// desfaz.
func swapFile(ctx context.Context, o Options, source, file, bak string) error {
	part := fmt.Sprintf("%s.restore-%d", file, os.Getpid())
	defer func() { _ = os.Remove(part) }() // cópia pela metade
	if err := copyFile(source, part); err != nil {
		return discard(fmt.Errorf("copiar banco: %w", err), bak)
	}
	if _, err := o.noReturn(ctx); err != nil {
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

// restoreYAML copia os .yaml de src para conf. Se falha no meio, devolve junto
// com o erro as linhas do que já fez, para o relatório dizer onde ficou cada .bak.
func restoreYAML(src, conf string, force bool, ts string) ([]string, error) {
	names, err := yamlFiles(src)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	if conf == "" {
		return nil, errors.New("restore: diretório de config não informado")
	}
	if err := os.MkdirAll(conf, 0o755); err != nil {
		return nil, err
	}
	var report []string
	for _, name := range names {
		dst := filepath.Join(conf, name)
		previous := ""
		if info, err := os.Lstat(dst); err == nil {
			if !force {
				report = append(report, fmt.Sprintf("conf/%s mantido (já existe; use --force para sobrescrever)", name))
				continue
			}
			if _, err := os.Stat(dst); errors.Is(err, fs.ErrNotExist) {
				// symlink quebrado: não há conteúdo para o .bak, só sai do caminho
				if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return report, err
				}
			} else {
				// copyToFree: dois --force no mesmo segundo não apagam o primeiro .bak,
				// nem um depois do outro nem ao mesmo tempo
				bak, err := copyToFree(dst, dst+".bak-"+ts)
				if err != nil {
					return report, err
				}
				if info.Mode()&fs.ModeSymlink != 0 {
					if err := os.Remove(dst); err != nil {
						return report, err
					}
				}
				previous = " (anterior em conf/" + filepath.Base(bak) + ")"
			}
		}
		if err := copyFile(filepath.Join(src, name), dst); err != nil {
			if previous != "" { // dst pode ter ficado pela metade: o .bak tem o original
				report = append(report, "conf/"+name+" não restaurado"+previous)
			} else {
				_ = os.Remove(dst) // não existia: não deixa um .yaml pela metade
			}
			return report, err
		}
		report = append(report, "conf/"+name+" restaurado"+previous)
	}
	return report, nil
}
