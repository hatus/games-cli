package backup

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// privateMode é o modo dos arquivos com dados da pessoa: só o dono lê.
const privateMode fs.FileMode = 0o600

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

// createPrivate cria name só para o dono e o abre para escrita; falha se já existe.
func createPrivate(name string) (*os.File, error) {
	return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateMode)
}

// reservePrivate cria name vazio, só para o dono; falha se já existe.
func reservePrivate(name string) error {
	reserved, err := createPrivate(name)
	if err != nil {
		return err
	}
	if err := reserved.Close(); err != nil {
		return errors.Join(err, os.Remove(name))
	}
	return nil
}

// reserveDatabase cria vazio, só para o dono, o banco que o SQLite vai preencher.
// Se um jogo o criou antes, fica como está. Um link que não leva a um arquivo é
// recusado: o SQLite criaria o alvo com o modo padrão. Entre esta conferência e a
// abertura do banco, confia-se em que só o dono escreve no diretório dele.
func reserveDatabase(file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	err := reservePrivate(file)
	if errors.Is(err, fs.ErrExist) {
		return checkLink(file)
	}
	return err
}

// databaseExists diz se há um banco em file. Um link que não leva a um arquivo,
// e um Stat que falha, não são "sem banco": param o restore.
func databaseExists(file string) (bool, error) {
	// o Lstat separa o que não existe de um link cujo alvo não existe
	if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err := checkLink(file); err != nil {
		return false, err
	}
	if _, err := os.Stat(file); err != nil {
		return false, err
	}
	return true, nil
}

// checkLink recusa file se ele é um link que não leva a um arquivo.
func checkLink(file string) error {
	info, err := os.Lstat(file)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return err
	}
	if _, err := os.Stat(file); err != nil {
		return fmt.Errorf("o banco %s é um link simbólico que não leva a um arquivo: %w", file, err)
	}
	return nil
}

// stagingPath devolve onde escrever o arquivo que um rename vai pôr em target,
// num diretório novo ao lado dele: nada que já existia é reaproveitado, e o
// cleanup só apaga o que é da operação.
func stagingPath(target string) (path string, cleanup func(), err error) {
	dir, err := os.MkdirTemp(filepath.Dir(target), ".games-cli-*")
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(dir, filepath.Base(target)), func() { _ = os.RemoveAll(dir) }, nil
}

func copyFile(src, dst string) error {
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	return writeFrom(dst, source)
}

// copyNew copia src para um dst novo e privado; falha se dst já existe.
func copyNew(src, dst string) error {
	out, err := createPrivate(dst)
	if err != nil {
		return err
	}
	return fill(out, src)
}

// writeFrom grava r em dst. Um arquivo novo nasce privado; um que já existe
// mantém o modo.
func writeFrom(dst string, r io.Reader) error {
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, privateMode)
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
	source, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = source.Close() }()
	var out *os.File
	for { // ErrExist: outra execução pegou o nome entre o freeName e o OpenFile
		out, err = createPrivate(freeName(base))
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, source)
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
	for _, dirEntry := range entries {
		if dirEntry.Type().IsRegular() && yamlName.MatchString(dirEntry.Name()) {
			names = append(names, dirEntry.Name())
		}
	}
	return names, err
}
