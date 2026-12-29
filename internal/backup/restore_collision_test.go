package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatus/games-cli/internal/score"
)

// Um .bak-wal, um .part ou um .restore que já existiam não são do restore: ele
// escolhe outro nome e nunca os sobrescreve nem apaga.

const alien = "arquivo de outra pessoa"

// alienFile grava um arquivo alheio com um modo próprio, para acusar chmod.
func (e env) alienFile(path string) {
	e.t.Helper()
	e.write(path, alien)
	e.must(os.Chmod(path, 0o640))
}

func (e env) wantUntouched(path string) {
	e.t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		e.t.Errorf("o arquivo que já existia sumiu: %v", err)
		return
	}
	if info.Mode() != 0o640 || e.read(path) != alien {
		e.t.Errorf("o arquivo que já existia mudou: modo %v", info.Mode())
	}
}

func (e env) wantBaks(want ...string) {
	e.t.Helper()
	var found []string
	for _, path := range e.glob(e.db + ".bak-*") {
		found = append(found, strings.TrimPrefix(path, e.db+".bak-"))
	}
	if fmt.Sprint(found) != fmt.Sprint(want) {
		e.t.Errorf(".bak: %v, esperava %v", found, want)
	}
}

// collision prepara um banco atual no estado dado, com um .bak-ts-wal alheio, e
// devolve o banco de origem da troca.
func collision(t *testing.T, current string) (env, Options, string) {
	t.Helper()
	commonUmask(t)
	testEnv, file := standard(t)
	source := filepath.Join(testEnv.dir, "origem.db")
	testEnv.write(source, testEnv.backupDatabase(importedRow))
	opts := testEnv.prepare(current, file)
	testEnv.alienFile(testEnv.db + ".bak-ts-wal")
	return testEnv, opts, source
}

func restoreFunc(opts Options) func(context.Context, Options, string, string) ([]string, error) {
	if opts.Merge {
		return mergeDB
	}
	return replaceDB
}

var withCurrent = []string{currentReplaced, currentMerged, currentUnreadable, currentNewer}

func TestRestoreSkipsNameWithExistingWAL(t *testing.T) {
	for _, current := range withCurrent {
		t.Run(current, func(t *testing.T) {
			testEnv, opts, source := collision(t, current)

			_, err := restoreFunc(opts)(ctx, opts, source, "ts")

			testEnv.must(err)
			testEnv.wantUntouched(testEnv.db + ".bak-ts-wal")
			testEnv.wantBaks("ts-2", "ts-wal")
			testEnv.wantPrivate(testEnv.db + ".bak-ts-2")
		})
	}
}

// Com um -wal de verdade, o par inteiro vai para o outro nome.
func TestRestoreSavesPairUnderFreeName(t *testing.T) {
	testEnv, opts, source := collision(t, currentNewer)
	testEnv.play(currentNewer)
	testEnv.alienFile(testEnv.db + ".bak-ts-2") // o -2 também já existe
	testEnv.alienFile(testEnv.db + ".bak-ts-3-wal")

	_, err := replaceDB(ctx, opts, source, "ts")

	testEnv.must(err)
	for _, name := range []string{".bak-ts-wal", ".bak-ts-2", ".bak-ts-3-wal"} {
		testEnv.wantUntouched(testEnv.db + name)
	}
	testEnv.wantBaks("ts-2", "ts-3-wal", "ts-4", "ts-4-wal", "ts-wal")
	testEnv.wantPrivate(testEnv.db+".bak-ts-4", testEnv.db+".bak-ts-4-wal")
}

func TestRestoreFailureKeepsExistingWAL(t *testing.T) {
	for _, current := range withCurrent {
		t.Run(current, func(t *testing.T) {
			testEnv, opts, _ := collision(t, current)
			missing := filepath.Join(testEnv.dir, "nada", "scores.db")

			if _, err := restoreFunc(opts)(ctx, opts, missing, "ts"); err == nil {
				t.Fatal("esperava a falha")
			}

			testEnv.wantUntouched(testEnv.db + ".bak-ts-wal")
			testEnv.wantBaks("ts-wal")
		})
	}
}

func TestRestoreCancelKeepsExistingWAL(t *testing.T) {
	for _, current := range withCurrent {
		t.Run(current, func(t *testing.T) {
			testEnv, opts, source := collision(t, current)
			canceled, cancel := context.WithCancel(ctx)
			defer cancel()
			opts.onNoReturn = func() { t.Error("chegou ao passo que não se desfaz") }
			cancel()

			if _, err := restoreFunc(opts)(canceled, opts, source, "ts"); !errors.Is(err, errInterrupted) {
				t.Errorf("esperava interrompido: %v", err)
			}

			testEnv.wantUntouched(testEnv.db + ".bak-ts-wal")
			testEnv.wantBaks("ts-wal")
		})
	}
}

// A cópia do -wal falha (é um diretório): sai só o que a operação criou.
func TestFailedWALCopyKeepsExistingWAL(t *testing.T) {
	testEnv, opts, source := collision(t, currentUnreadable)
	testEnv.must(os.Mkdir(testEnv.db+"-wal", 0o700))
	// o Open de verdade pararia no -wal; aqui ele chega à cópia do banco ilegível
	opts.open = func(string) (*score.Store, error) { return nil, &score.VersionError{Found: 9} }

	_, err := replaceDB(ctx, opts, source, "ts")

	if err == nil || !strings.Contains(err.Error(), "-wal") {
		t.Fatalf("esperava a falha da cópia do -wal: %v", err)
	}

	testEnv.wantUntouched(testEnv.db + ".bak-ts-wal")
	testEnv.wantBaks("ts-wal")
}

func TestRestoreKeepsExistingSwapFile(t *testing.T) {
	testEnv, opts, source := collision(t, currentUnreadable)
	leftover := fmt.Sprintf("%s.restore-%d", testEnv.db, os.Getpid())
	testEnv.alienFile(leftover)

	_, err := replaceDB(ctx, opts, source, "ts")

	testEnv.must(err)
	testEnv.wantUntouched(leftover)
	testEnv.wantPrivate(testEnv.db)
}

func TestCreateKeepsExistingPartFile(t *testing.T) {
	commonUmask(t)
	testEnv, _ := standard(t)
	file := filepath.Join(testEnv.dir, "b2.tar.gz")
	leftover := fmt.Sprintf("%s.part-%d", file, os.Getpid())
	testEnv.alienFile(leftover)

	testEnv.create("b2.tar.gz")

	testEnv.wantUntouched(leftover)
	testEnv.wantPrivate(file)
	entries, err := os.ReadDir(testEnv.dir)
	testEnv.must(err)
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), ".games-cli-") {
			t.Errorf("sobrou o temporário %s", entry.Name())
		}
	}
}

// Um -journal de antes também vale para o .bak: o nome está ocupado.
func TestRestoreKeepsExistingJournal(t *testing.T) {
	for _, current := range withCurrent {
		for _, outcome := range []string{"sucesso", "falha"} {
			t.Run(current+"/"+outcome, func(t *testing.T) {
				testEnv, opts, source := collision(t, current)
				testEnv.must(os.Remove(testEnv.db + ".bak-ts-wal"))
				testEnv.alienFile(testEnv.db + ".bak-ts-journal")
				want := []string{"ts-2", "ts-journal"}
				if outcome == "falha" {
					source = filepath.Join(testEnv.dir, "nada", "scores.db")
					want = []string{"ts-journal"}
				}

				_, err := restoreFunc(opts)(ctx, opts, source, "ts")

				if (err == nil) != (outcome == "sucesso") {
					t.Fatalf("resultado inesperado: %v", err)
				}
				testEnv.wantUntouched(testEnv.db + ".bak-ts-journal")
				testEnv.wantBaks(want...)
			})
		}
	}
}
