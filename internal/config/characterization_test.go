package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Uma chave comum mudada na tela do jogo vai para o <jogo>.yaml; o games.yaml
// fica como estava.
func TestSaveCommonKeyInGameFile(t *testing.T) {
	dir := t.TempDir()
	const common = "# comum\nresume_seconds: 5 # espera\n"
	writeYAML(t, filepath.Join(dir, "games.yaml"), common)
	writeYAML(t, filepath.Join(dir, "x.yaml"), "# meu\nsound: true\n")

	err := Save(dir, "x", saveSchema, Values{ResumeSecondsKey: 7})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"games.yaml": common,
		"x.yaml":     "# meu\nsound: true\nresume_seconds: 7\n",
	} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, quero %q", name, got, want)
		}
	}
}
