package sound

import (
	"path/filepath"
	"testing"
)

// Protege a mensagem que a pessoa vê e o diretório dos sons.
func TestFailureMessage(t *testing.T) {
	if want := "não foi possível reproduzir o som do jogo"; soundFailed != want {
		t.Errorf("mensagem = %q, quero %q", soundFailed, want)
	}
}

func TestDir(t *testing.T) {
	t.Setenv("HOME", "/h")
	for _, step := range []struct{ name, override, data, want string }{
		{"padrão", "", "", "/h/.local/share/games-cli/sounds"},
		{"XDG_DATA_HOME", "", "/x", "/x/games-cli/sounds"},
		{"GAMES_CLI_SOUNDS", "/s", "/x", "/s"},
	} {
		t.Setenv("GAMES_CLI_SOUNDS", step.override)
		t.Setenv("XDG_DATA_HOME", step.data)
		if got := Dir(); got != filepath.FromSlash(step.want) {
			t.Errorf("%s: Dir() = %q, quero %q", step.name, got, step.want)
		}
	}
}
