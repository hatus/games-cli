package backup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// restoreYAML copia os .yaml de src para conf. Se falha no meio, devolve junto
// com o erro as linhas do que já fez, para o relatório dizer onde ficou cada .bak.
func restoreYAML(src, conf string, force bool, timestamp string) ([]string, error) {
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
		line, err := restoreConfig(filepath.Join(src, name), filepath.Join(conf, name), force, timestamp)
		if line != "" {
			report = append(report, line)
		}
		if err != nil {
			return report, err
		}
	}
	return report, nil
}

// restoreConfig restaura um .yaml e devolve a linha do relatório, que pode vir
// junto de um erro.
func restoreConfig(source, destination string, force bool, timestamp string) (string, error) {
	label := "conf/" + filepath.Base(destination)
	previous := ""
	if info, err := os.Lstat(destination); err == nil {
		if !force {
			return label + " mantido (já existe; use --force para sobrescrever)", nil
		}
		previous, err = setAside(destination, info, timestamp)
		if err != nil {
			return "", err
		}
	}
	if err := copyFile(source, destination); err != nil {
		if previous == "" {
			_ = os.Remove(destination) // não existia: não deixa um .yaml pela metade
			return "", err
		}
		// o destino pode ter ficado pela metade: o .bak tem o original
		return label + " não restaurado" + previous, err
	}
	return label + " restaurado" + previous, nil
}

// setAside guarda o .yaml atual num .bak antes de ser sobrescrito e devolve o
// trecho do relatório que diz onde ele ficou.
func setAside(destination string, info fs.FileInfo, timestamp string) (string, error) {
	if _, err := os.Stat(destination); errors.Is(err, fs.ErrNotExist) {
		// symlink quebrado: não há conteúdo para o .bak, só sai do caminho
		if err := os.Remove(destination); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		return "", nil
	}
	// copyToFree: dois --force no mesmo segundo não apagam o primeiro .bak, nem
	// um depois do outro nem ao mesmo tempo
	bak, err := copyToFree(destination, destination+".bak-"+timestamp)
	if err != nil {
		return "", err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		if err := os.Remove(destination); err != nil {
			return "", err
		}
	}
	return " (anterior em conf/" + filepath.Base(bak) + ")", nil
}
