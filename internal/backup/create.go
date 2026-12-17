package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/hatus/games-cli/internal/score"
)

// Create gera o backup e devolve o caminho do arquivo.
func Create(ctx context.Context, opts Options) (created string, err error) {
	defer func() { err = interrupted(ctx, err) }()
	file := opts.File
	if file == "" {
		file = "games-cli-backup-" + stamp() + ".tar.gz"
	}
	if err := reserveFile(file); err != nil {
		return "", err
	}
	defer func() {
		if err != nil { // falhou ou foi interrompido: o nome reservado é nosso
			_ = os.Remove(file)
		}
	}()
	tmp, err := os.MkdirTemp("", "games-cli-backup.*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	entries, err := collectEntries(ctx, opts, tmp)
	if err != nil {
		return "", err
	}
	return file, replaceWithArchive(ctx, file, entries)
}

// reserveFile cria file com O_EXCL: outra execução que escolha o mesmo arquivo
// recebe "já existe", em vez de o rename no fim do Create sobrescrever o dela.
func reserveFile(file string) error {
	reserved, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("já existe: %s", file)
	}
	if err != nil {
		return err
	}
	if err := reserved.Close(); err != nil {
		_ = os.Remove(file)
		return err
	}
	return nil
}

// collectEntries monta o conteúdo do backup: o manifesto, o banco (copiado para
// tmp) e os .yaml.
func collectEntries(ctx context.Context, opts Options, tmp string) ([]entry, error) {
	snapshot := filepath.Join(tmp, database)
	version, err := snapshotDB(ctx, opts.dbPath(), snapshot)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(snapshot)
	if err != nil {
		return nil, err
	}
	configs, err := configEntries(opts.Conf)
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, config := range configs {
		files = append(files, config.name)
	}
	info, err := buildManifest(version, append(files, database))
	if err != nil {
		return nil, err
	}
	entries := []entry{{manifest, info}, {database, data}, {confDir + "/", nil}}
	return append(entries, configs...), nil
}

// configEntries são os .yaml de conf; conf vazio não leva nenhum.
func configEntries(conf string) ([]entry, error) {
	if conf == "" {
		return nil, nil
	}
	names, err := yamlFiles(conf)
	if err != nil {
		return nil, err
	}
	var entries []entry
	for _, name := range names {
		content, err := os.ReadFile(filepath.Join(conf, name))
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry{confDir + "/" + name, content})
	}
	return entries, nil
}

func buildManifest(version int, files []string) ([]byte, error) {
	return json.MarshalIndent(map[string]any{
		"app": app, "format": format, "user_version": version,
		"created_at": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"files":      files,
	}, "", "  ")
}

// replaceWithArchive escreve ao lado e renomeia: um backup interrompido não fica
// pela metade.
func replaceWithArchive(ctx context.Context, file string, entries []entry) error {
	part := fmt.Sprintf("%s.part-%d", file, os.Getpid())
	defer func() { _ = os.Remove(part) }() // depois do rename não existe mais
	if err := writeArchive(part, entries); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return errInterrupted
	}
	return os.Rename(part, file)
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
