package config

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var saveSchema = []Field{
	{Key: "board", Kind: String, Default: "auto", Match: regexp.MustCompile(`^(auto|\d+x\d+)$`)},
	{Key: "sound", Kind: Bool, Default: true},
}

// O games.yaml vale para todos os jogos, o <jogo>.yaml vence e as chaves comuns
// são aceitas sem estar no schema do jogo.
func TestLoadMergesCommonAndGame(t *testing.T) {
	dir := t.TempDir()
	writeYAML(t, filepath.Join(dir, "games.yaml"), "board: 9x9\nresume_seconds: 1\n")
	writeYAML(t, filepath.Join(dir, "x.yaml"), "board: 30x20\n")
	for game, want := range map[string]string{"x": "30x20", "": "9x9"} {
		values, warnings := Load(dir, game, saveSchema)
		if values.Text("board") != want || values.Int(ResumeSecondsKey) != 1 || !values.Bool(PauseOnFocusOutKey) || len(warnings) != 0 {
			t.Errorf("jogo %q: %v, avisos %q", game, values, warnings)
		}
	}
}

func TestGameOverridesCommonDefault(t *testing.T) {
	schema := []Field{{Key: ResumeSecondsKey, Kind: Int, Default: 0, Max: 10}}
	values, _ := Load("", "x", schema)
	if got := values.Int(ResumeSecondsKey); got != 0 {
		t.Errorf("o padrão do jogo vale sobre o comum: %d", got)
	}
}

func TestDir(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GAMES_CLI_CONF", "")
	for _, step := range []struct{ env, value, want string }{
		{"", "", "/h/.config/games-cli"},
		{"XDG_CONFIG_HOME", "/x", "/x/games-cli"},
		{"GAMES_CLI_CONF", "/c", "/c"},
	} {
		if step.env != "" {
			t.Setenv(step.env, step.value)
		}
		if got := Dir(); got != step.want {
			t.Errorf("Dir() = %q, esperava %q", got, step.want)
		}
	}
}

func writeYAML(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
