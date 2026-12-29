package backup

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/hatus/games-cli/internal/score"
)

// wantPrivate confere que só o dono lê cada arquivo.
func (e env) wantPrivate(files ...string) {
	e.t.Helper()
	for _, file := range files {
		info, err := os.Stat(file)
		e.must(err)
		if mode := info.Mode().Perm(); mode != 0o600 {
			e.t.Errorf("%s com modo %04o, esperava 0600", filepath.Base(file), mode)
		}
	}
}

// wantPrivateMembers confere o modo de cada arquivo comum dentro do backup, que
// vale para quem o extrai com o tar do sistema.
func (e env) wantPrivateMembers(file string) {
	e.t.Helper()
	opened, err := os.Open(file)
	e.must(err)
	defer func() { _ = opened.Close() }()
	unzipped, err := gzip.NewReader(opened)
	e.must(err)
	regular := 0
	for reader := tar.NewReader(unzipped); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		e.must(err)
		if header.Typeflag != tar.TypeReg {
			continue
		}
		regular++
		if header.Mode != 0o600 {
			e.t.Errorf("membro %s com modo %04o, esperava 0600", header.Name, header.Mode)
		}
	}
	if regular != 4 { // manifest, banco e dois .yaml
		e.t.Fatalf("membros comuns: %d", regular)
	}
}

// commonUmask fixa a umask usual: com 077 os testes de modo passariam à toa.
func commonUmask(t *testing.T) {
	t.Helper()
	previous := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(previous) })
}

// share deixa os arquivos legíveis por todos: uma cópia que herde o modo da
// origem reprova.
func (e env) share(files ...string) {
	e.t.Helper()
	for _, file := range files {
		e.must(os.Chmod(file, 0o644))
	}
}

func TestCreatePrivateBackup(t *testing.T) {
	commonUmask(t)
	t.Run("nome dado", func(t *testing.T) {
		testEnv, file := standard(t)
		testEnv.wantPrivate(file)
		testEnv.wantPrivateMembers(file)
	})
	t.Run("nome padrão", func(t *testing.T) {
		testEnv, _ := standard(t)
		t.Chdir(testEnv.dir)
		file, err := Create(ctx, Options{Conf: testEnv.conf, DB: testEnv.db})
		testEnv.must(err)
		testEnv.wantPrivate(file)
		testEnv.wantPrivateMembers(file)
	})
	t.Run("temporário que já existia", func(t *testing.T) {
		testEnv, _ := standard(t)
		file := filepath.Join(testEnv.dir, "b2.tar.gz")
		part := fmt.Sprintf("%s.part-%d", file, os.Getpid())
		testEnv.write(part, "sobra")
		testEnv.share(part)

		testEnv.create("b2.tar.gz")

		testEnv.wantPrivate(file)
	})
}

func TestRestorePrivateBak(t *testing.T) {
	commonUmask(t)
	for _, testCase := range []struct {
		current string
		files   int // .bak, e .bak-wal quando há um -wal de verdade
	}{
		{currentReplaced, 1},
		{currentMerged, 1},
		{currentUnreadable, 1},
		{currentNewer, 2},
	} {
		t.Run(testCase.current, func(t *testing.T) {
			testEnv, file := standard(t)
			current := testCase.current
			opts := testEnv.prepare(current, file)
			testEnv.share(testEnv.db)
			if testCase.files == 2 {
				testEnv.play(current)
				testEnv.share(testEnv.db + "-wal")
			}
			if current == currentNewer {
				if store, err := score.Open(testEnv.db); !score.Unreadable(err) {
					_ = store.Close()
					t.Fatalf("fixture: o banco deveria ser recusado: %v", err)
				}
			}

			testEnv.restore(opts)

			baks := testEnv.glob(testEnv.db + ".bak-*")
			if len(baks) != testCase.files {
				t.Fatalf(".bak: %v, esperava %d arquivo(s)", baks, testCase.files)
			}
			if testCase.files == 2 && !strings.HasSuffix(baks[1], "-wal") {
				t.Fatalf("falta o .bak-wal: %v", baks)
			}
			testEnv.wantPrivate(baks...)
		})
	}
}

func TestRestorePrivateYAMLBak(t *testing.T) {
	commonUmask(t)
	testEnv, file := standard(t)
	testEnv.share(testEnv.yaml("games.yaml"), testEnv.yaml("snake.yaml"))
	opts := testEnv.options(file)
	opts.Force = true

	testEnv.restore(opts)

	baks := testEnv.glob(testEnv.yaml("*.bak-*"))
	if len(baks) != 2 {
		t.Fatalf(".bak dos yaml: %v", baks)
	}
	testEnv.wantPrivate(baks...)
}
