package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/sound"
)

// xdgCases é a mesma matriz do scripts/test-install.sh: a variável vale se for
// absoluta; senão $HOME, se for absoluto; senão não há diretório. ABS vira um
// diretório temporário.
var xdgCases = []struct{ name, variable, home, want string }{
	{"variável absoluta", "ABS/xdg", "ABS/home", "ABS/xdg"},
	{"variável relativa", "rel", "ABS/home", "ABS/home/fallback"},
	{"variável vazia", "", "ABS/home", "ABS/home/fallback"},
	{"variável absoluta, HOME relativo", "ABS/xdg", "rel-home", "ABS/xdg"},
	{"variável relativa, HOME relativo", "rel", "rel-home", ""},
	{"variável vazia, HOME vazio", "", "", ""},
}

// clearOverrides tira as variáveis próprias do app, que venceriam o XDG.
func clearOverrides(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GAMES_CLI_CONF", "GAMES_CLI_DB", "GAMES_CLI_SOUNDS"} {
		t.Setenv(name, "")
	}
}

func expand(path, root string) string {
	if len(path) >= 3 && path[:3] == "ABS" {
		return root + path[3:]
	}
	return path
}

func under(base, fallback string, elements ...string) string {
	if base == "" {
		return ""
	}
	if filepath.Base(base) == "fallback" {
		base = filepath.Join(filepath.Dir(base), fallback)
	}
	return filepath.Join(append([]string{base}, elements...)...)
}

func TestXDGMatrix(t *testing.T) {
	for _, testCase := range xdgCases {
		t.Run(testCase.name, func(t *testing.T) {
			clearOverrides(t)
			root := t.TempDir()
			variable, want := expand(testCase.variable, root), expand(testCase.want, root)
			t.Setenv("HOME", expand(testCase.home, root))
			t.Setenv("XDG_CONFIG_HOME", variable)
			t.Setenv("XDG_DATA_HOME", variable)
			data := filepath.Join(".local", "share")
			for _, got := range []struct{ what, path, want string }{
				{"config.Dir", config.Dir(), under(want, ".config", "games-cli")},
				{"sound.Dir", sound.Dir(), under(want, data, "games-cli", "sounds")},
				{"score.DefaultPath", score.DefaultPath(), under(want, data, "games-cli", "scores.db")},
			} {
				if got.path != got.want {
					t.Errorf("%s = %q, esperava %q", got.what, got.path, got.want)
				}
			}
		})
	}
}

// Sem base absoluta, nada do diretório atual é lido, criado nem alterado.
func TestNoAbsoluteBaseLeavesCurrentDirAlone(t *testing.T) {
	testRig := newRig(t)
	clearOverrides(t)
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, "relativo")
	}
	current := t.TempDir()
	t.Chdir(current)
	for name, content := range map[string]string{"games.yaml": "resume_seconds: 9\n", "scores.db": "", "sounds/eat1.wav": ""} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := tree(t, current)

	values, warnings := config.Load(config.Dir(), "snake", nil)
	if values.Int(config.ResumeSecondsKey) != 3 || len(warnings) != 0 {
		t.Errorf("leu config do diretório atual: %v, avisos %q", values, warnings)
	}
	if err := config.Save(config.Dir(), "snake", nil, config.Values{config.ResumeSecondsKey: 1}); err == nil {
		t.Error("Save sem diretório devia falhar")
	}
	if _, err := score.Open(score.DefaultPath()); !errors.Is(err, score.ErrNoPath) {
		t.Errorf("score.Open = %v, esperava ErrNoPath", err)
	}
	for _, args := range [][]string{{"scores"}, {"backup"}, {"restore", "b.tar.gz"}} {
		got := testRig.run(args...)
		expect(t, got, 1)
		contains(t, got.err, score.ErrNoPath.Error(), args[0])
	}
	if after := tree(t, current); !slices.Equal(before, after) {
		t.Errorf("o diretório atual mudou: %q, antes %q", after, before)
	}
}

// tree lista o diretório com o conteúdo de cada arquivo.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var entries []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			entries = append(entries, path+"/")
			return nil
		}
		content, err := os.ReadFile(path) //nolint:gosec // diretório do próprio teste
		entries = append(entries, path+"="+string(content))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}
