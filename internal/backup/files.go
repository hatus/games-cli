package backup

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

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
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	return writeFrom(dst, source)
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
	source, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = source.Close() }()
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
