package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// O banco atual pode ser um link. Se ele não leva a um arquivo, o restore para
// antes de o SQLite o seguir e criar o alvo com o modo padrão.

// linkDatabase troca o banco atual por um link para target.
func (e env) linkDatabase(target string) {
	e.t.Helper()
	e.must(os.Symlink(target, e.db))
}

func (e env) wantLink(target string) {
	e.t.Helper()
	found, err := os.Readlink(e.db)
	if err != nil || found != target {
		e.t.Errorf("o link mudou: %q %v", found, err)
	}
}

func TestRestoreRefusesUnresolvedDatabaseLink(t *testing.T) {
	links := map[string]func(env) string{
		"alvo ausente": func(e env) string { return filepath.Join(e.dir, "alvo.db") },
		"ciclo":        func(e env) string { return e.db },
	}
	for name, target := range links {
		for _, current := range []string{currentMissing, currentMergedMissing} {
			t.Run(name+"/"+current, func(t *testing.T) {
				commonUmask(t)
				testEnv, _ := standard(t)
				opts := testEnv.prepare(current, testEnv.backupWith(testEnv.backupDatabase(importedRow)))
				pointsTo := target(testEnv)
				testEnv.linkDatabase(pointsTo)
				isolateTmp(t)

				err := testEnv.refused(t.Context(), current, opts) // acusa alvo, .bak e .yaml novos

				testEnv.wantLink(pointsTo)
				if err != nil && !strings.Contains(err.Error(), "link simbólico") {
					t.Errorf("recusa por outro motivo: %v", err)
				}
			})
		}
	}
}

// Um link que leva a um banco continua valendo: o link fica e o alvo recebe as
// partidas, sem mudar de modo.
func TestRestoreFollowsValidDatabaseLink(t *testing.T) {
	for _, current := range []string{currentReplaced, currentMerged} {
		t.Run(current, func(t *testing.T) {
			testEnv, file := standard(t)
			opts := testEnv.prepare(current, file)
			target := filepath.Join(testEnv.dir, "alvo.db")
			testEnv.must(os.Rename(testEnv.db, target))
			testEnv.must(os.Chmod(target, 0o640))
			testEnv.linkDatabase(target)

			testEnv.restore(opts)

			testEnv.wantLink(target)
			info, err := os.Stat(target)
			testEnv.must(err)
			if info.Mode().Perm() != 0o640 {
				t.Errorf("o modo do alvo mudou: %v", info.Mode())
			}
			testEnv.wantScores("alvo", 20, 10)
		})
	}
}

// Um jogo pode criar o banco entre o Stat e a reserva: o arquivo comum fica.
func TestReserveDatabaseKeepsRegularFile(t *testing.T) {
	testEnv := newEnv(t)
	testEnv.must(reserveDatabase(testEnv.db))
	testEnv.write(testEnv.db, "do jogo")
	testEnv.must(reserveDatabase(testEnv.db))
	if testEnv.read(testEnv.db) != "do jogo" {
		t.Error("o arquivo do jogo mudou")
	}
}
