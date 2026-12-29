package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type entry struct {
	name string
	data []byte // nil num diretório
}

// writeArchive cria file, privado; falha se já existe.
func writeArchive(file string, entries []entry) (err error) {
	output, err := createPrivate(file)
	if err != nil {
		return err
	}
	gzipWriter := gzip.NewWriter(output)
	tarWriter := tar.NewWriter(gzipWriter)
	defer func() { err = errors.Join(err, tarWriter.Close(), gzipWriter.Close(), output.Close()) }()
	now := time.Now()
	for _, item := range entries {
		header := &tar.Header{Name: item.name, Typeflag: tar.TypeReg, Mode: int64(privateMode), Size: int64(len(item.data)), ModTime: now}
		if item.data == nil {
			header.Typeflag, header.Mode = tar.TypeDir, 0o755
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			return err
		}
		if _, err := io.Copy(tarWriter, bytes.NewReader(item.data)); err != nil {
			return err
		}
	}
	return nil
}

// extract confere cada entrada antes de gravá-la em dir.
func extract(file, dir string, limit int64) error {
	archive, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	gzipReader, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("backup recusado: %w", err)
	}
	if err := os.Mkdir(filepath.Join(dir, confDir), 0o700); err != nil {
		return err
	}
	// o gzip comprime zeros mil vezes: um arquivo pequeno poderia encher o disco
	unzipped := &capped{r: gzipReader, limit: limit, left: limit}
	tarReader := tar.NewReader(unzipped)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		// ErrInsecurePath vem com o header: a conferência abaixo dá a mensagem
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return fmt.Errorf("backup recusado: %w", err)
		}
		if err := extractEntry(header, tarReader, dir); err != nil {
			return err
		}
	}
	// o tar acaba antes do gzip: só lendo até o fim o CRC é conferido
	if _, err := io.Copy(io.Discard, unzipped); err != nil {
		return fmt.Errorf("backup recusado: %w", err)
	}
	return nil
}

// extractEntry recusa o que não está na lista do backup e grava o resto em dir.
func extractEntry(header *tar.Header, content io.Reader, dir string) error {
	name := header.Name
	if strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
		return fmt.Errorf("backup recusado: entrada insegura '%s'", name)
	}
	// o tar do macOS grava os atributos estendidos em entradas "._nome"
	if strings.HasPrefix(path.Base(name), "._") {
		return nil
	}
	clean := strings.TrimPrefix(name, "./")
	if !expected(clean) {
		return fmt.Errorf("backup recusado: entrada inesperada '%s'", name)
	}
	switch header.Typeflag {
	case tar.TypeDir:
		return nil
	case tar.TypeReg: // um nome repetido sobrescreve: um backup antigo repete
		if cleaned := path.Clean(clean); cleaned == "." || cleaned == confDir { // nomes de diretório
			return fmt.Errorf("backup recusado: entrada inesperada '%s'", name)
		}
		return writeFrom(filepath.Join(dir, clean), damaged{content})
	default:
		return fmt.Errorf("backup recusado: '%s' não é arquivo comum", name)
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

func (c *capped) Read(buffer []byte) (int, error) {
	if c.left < 0 {
		return 0, c.tooBig()
	}
	count, err := c.r.Read(buffer)
	c.left -= int64(count)
	if c.left < 0 {
		return count + int(c.left), c.tooBig() // entrega só o que cabe no limite
	}
	return count, err
}

func (c *capped) tooBig() error {
	return fmt.Errorf("descompactado passa do limite de %d bytes", c.limit)
}

// damaged marca os erros de leitura do arquivo (truncado, gzip corrompido) como
// defeito do backup; os de gravação no disco seguem como vieram.
type damaged struct{ r io.Reader }

func (d damaged) Read(buffer []byte) (int, error) {
	count, err := d.r.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("backup recusado: %w", err)
	}
	return count, err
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
	var header struct {
		App    string
		Format int
	}
	data, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(data, &header)
	}
	if err != nil || header.App != app {
		return errors.New("backup recusado: manifest.json inválido")
	}
	if header.Format > format {
		return fmt.Errorf("backup de formato mais novo (%d); atualize o games-cli", header.Format)
	}
	return nil
}
