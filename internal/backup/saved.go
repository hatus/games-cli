package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// As cópias .bak do banco atual. O SQLite lê o .bak junto com o -wal e o
// -journal dele, e apaga um -journal que não lhe serve: a operação só usa um
// nome em que os três estão livres e só apaga o que ela mesma criou.

// savedCopy é a cópia de um banco que não abre.
type savedCopy struct {
	path   string // vazio se não havia o que copiar
	hasWAL bool
}

func (c savedCopy) files() []string {
	switch {
	case c.path == "":
		return nil
	case c.hasWAL:
		return []string{c.path, c.path + "-wal"}
	default:
		return []string{c.path}
	}
}

// reservePair cria vazios, só para o dono, um nome e o -wal dele: base, ou
// base-2, base-3... o primeiro em que o O_EXCL aceita os dois e o -journal.
func reservePair(base string) (main, wal *os.File, err error) {
	name := base
	for i := 2; ; i++ {
		main, wal, err = createPair(name)
		if !errors.Is(err, fs.ErrExist) {
			return main, wal, err
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

func createPair(name string) (main, wal *os.File, err error) {
	main, err = createPrivate(name)
	if err != nil {
		return nil, nil, err
	}
	wal, err = createPrivate(name + "-wal")
	if err != nil {
		return nil, nil, errors.Join(err, main.Close(), os.Remove(name))
	}
	if err = checkFree(name + "-journal"); err != nil {
		return nil, nil, errors.Join(err, wal.Close(), os.Remove(wal.Name()), main.Close(), os.Remove(name))
	}
	return main, wal, nil
}

// checkFree confere com O_EXCL que name não existe e solta a reserva: a operação
// não grava esse arquivo.
func checkFree(name string) error {
	if err := reservePrivate(name); err != nil {
		return err
	}
	return os.Remove(name)
}

// fill copia src para out e fecha out, mesmo que src não abra.
func fill(out *os.File, src string) (err error) {
	defer func() { err = errors.Join(err, out.Close()) }()
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	_, err = io.Copy(out, source)
	return err
}

// saveCurrent copia o banco aberto para .bak-<ts> e devolve o nome da cópia.
func saveCurrent(ctx context.Context, db *sql.DB, file, timestamp string) (string, error) {
	// o .bak fica reservado vazio (o VACUUM INTO aceita). O -wal só é reservado
	// para garantir que o nome não tem um de antes, que valeria para a cópia
	main, wal, err := reservePair(file + ".bak-" + timestamp)
	if err != nil {
		return "", err
	}
	bak := main.Name()
	if err := errors.Join(main.Close(), wal.Close(), os.Remove(wal.Name())); err != nil {
		return "", errors.Join(err, os.Remove(bak))
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", bak); err != nil {
		return "", errors.Join(interrupted(ctx, err), os.Remove(bak))
	}
	return bak, nil
}

// saveRaw copia um banco que não abre para .bak-<ts>. Leva o -wal: com outra
// conexão aberta, as últimas partidas ainda estão nele. Se a cópia falha, apaga
// o que criou, para não sobrar um .bak pela metade.
func saveRaw(file, timestamp string) (savedCopy, error) {
	main, wal, err := reservePair(file + ".bak-" + timestamp)
	if err != nil {
		return savedCopy{}, err
	}
	saved := savedCopy{path: main.Name(), hasWAL: true}
	err = fill(main, file)
	walErr := fill(wal, file+"-wal")
	if errors.Is(walErr, fs.ErrNotExist) { // banco sem -wal: a reserva não fica
		saved.hasWAL = false
		walErr = os.Remove(wal.Name())
	}
	if err = errors.Join(err, walErr); err != nil {
		return savedCopy{}, discard(err, saved.files()...)
	}
	return saved, nil
}

// discard apaga as cópias de uma operação que parou antes do passo que não se
// desfaz: o banco não mudou e elas não servem para nada. Recebe só arquivos que
// a própria operação criou.
func discard(err error, created ...string) error {
	for _, name := range created {
		if name != "" {
			_ = os.Remove(name)
		}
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
