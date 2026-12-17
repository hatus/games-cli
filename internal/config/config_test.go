package config

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var schema = []Field{
	{Key: "board", Kind: String, Default: "auto", Match: regexp.MustCompile(`^(?:auto|\d+x\d+)$`)},
	{Key: "wrap", Kind: Bool, Default: false},
	{Key: "speed.start", Kind: Int, Default: 8, Min: 1, Max: 60},
	{Key: "speed.max", Kind: Int, Default: 20, Min: 1, Max: 60},
}

var defaults = Values{
	"board": "auto", "wrap": false, "speed.start": 8, "speed.max": 20,
	"resume_seconds": 3, "pause_on_focus_out": true,
}

// load grava os arquivos num diretório temporário e carrega o jogo "x".
func load(t *testing.T, files map[string]string) (Values, []string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	values, warnings := Load(dir, "x", schema)
	for i := range warnings {
		warnings[i] = strings.TrimPrefix(warnings[i], dir+"/")
	}
	return values, warnings
}

// with são os padrões com as chaves de changes trocadas.
func with(changes Values) Values {
	want := maps.Clone(defaults)
	maps.Copy(want, changes)
	return want
}

func TestLoad(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		want     Values
		warnings []string
	}{
		{name: "sem arquivos: só os padrões", want: defaults},
		{
			name: "o jogo sobrepõe o comum, chave a chave",
			files: map[string]string{
				"games.yaml": "resume_seconds: 1\nwrap: true\nspeed:\n  start: 5\n",
				"x.yaml":     "speed:\n  start: 12\nboard: 30x20\n",
			},
			want: with(Values{"resume_seconds": 1, "wrap": true, "speed.start": 12, "board": "30x20"}),
		},
		{
			name:  "número entre aspas e bool como texto",
			files: map[string]string{"x.yaml": "speed:\n  start: \"9\"\nwrap: \"On\"\npause_on_focus_out: no\n"},
			want:  with(Values{"speed.start": 9, "wrap": true, "pause_on_focus_out": false}),
		},
		{
			name:  "inválidos voltam ao padrão, com um aviso cada, em ordem",
			files: map[string]string{"x.yaml": "speed:\n  start: 99\n  max: abc\nboard: grande\nwrap: talvez\nnova: 1\n"},
			want:  defaults,
			warnings: []string{
				"x.yaml: valor inválido em 'board' (grande), usando o padrão (auto)",
				"x.yaml: chave desconhecida 'nova', ignorada",
				"x.yaml: valor inválido em 'speed.max' (abc), usando o padrão (20)",
				"x.yaml: valor inválido em 'speed.start' (99), usando o padrão (8)",
				"x.yaml: valor inválido em 'wrap' (talvez), usando o padrão (false)",
			},
		},
		{
			name:  "vazio, mapa e lista no lugar de valor",
			files: map[string]string{"x.yaml": "board:\nwrap: {a: 1}\nspeed:\n  max: [1]\n  start: 0x10\n"},
			want:  defaults,
			warnings: []string{
				"x.yaml: valor inválido em 'board' (~), usando o padrão (auto)",
				"x.yaml: valor inválido em 'speed.max' (ARRAY), usando o padrão (20)",
				"x.yaml: valor inválido em 'speed.start' (0x10), usando o padrão (8)",
				"x.yaml: valor inválido em 'wrap' (HASH), usando o padrão (false)",
			},
		},
		{
			name:     "chave pontuada numa linha só é desconhecida",
			files:    map[string]string{"x.yaml": "speed.start: 5\n"},
			want:     defaults,
			warnings: []string{"x.yaml: chave desconhecida 'speed.start', ignorada"},
		},
		{
			name:  "documento que não é mapa e escalar no lugar de mapa",
			files: map[string]string{"games.yaml": "- lista\n", "x.yaml": "speed: 10\n"},
			want:  defaults,
			warnings: []string{
				"games.yaml: esperava um mapa de chaves, ignorado",
				"x.yaml: 'speed' deveria ser um mapa, usando o padrão",
			},
		},
		{
			name:  "null é texto, não vazio",
			files: map[string]string{"x.yaml": "board: null\nwrap: ~\n"},
			want:  defaults,
			warnings: []string{
				"x.yaml: valor inválido em 'board' (null), usando o padrão (auto)",
				"x.yaml: valor inválido em 'wrap' (~), usando o padrão (false)",
			},
		},
		{name: "arquivo só com comentário", files: map[string]string{"x.yaml": "# nada\n"}, want: defaults},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, warnings := load(t, testCase.files)
			if !maps.Equal(got, testCase.want) {
				t.Errorf("config: %v, esperava %v", got, testCase.want)
			}
			if !slices.Equal(warnings, testCase.warnings) {
				t.Errorf("avisos:\n%q\nesperava:\n%q", warnings, testCase.warnings)
			}
		})
	}
}

func TestBrokenYAML(t *testing.T) {
	got, warnings := load(t, map[string]string{"x.yaml": "a: [1\n  b: : :\n\t- x\n"})
	if !maps.Equal(got, defaults) {
		t.Errorf("config: %v", got)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "x.yaml: YAML inválido, ignorado (") {
		t.Errorf("avisos: %q", warnings)
	}
}

// Um .yaml que existe mas não se lê (aqui, um diretório) não é YAML inválido.
func TestUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "games.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, warnings := Load(dir, "x", schema)
	if !maps.Equal(got, defaults) {
		t.Errorf("config: %v", got)
	}
	prefix := filepath.Join(dir, "games.yaml") + ": não deu para ler, ignorado ("
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], prefix) {
		t.Errorf("avisos: %q", warnings)
	}
}

func TestGameOverridesCommonDefault(t *testing.T) {
	v, _ := Load("", "x", []Field{{Key: "resume_seconds", Kind: Int, Default: 0, Max: 10}})
	if got := v.Int("resume_seconds"); got != 0 {
		t.Errorf("o padrão do jogo vale sobre o comum: %d", got)
	}
}

func TestValuesAccessors(t *testing.T) {
	v, _ := Load("", "x", schema)
	if v.Int("speed.start") != 8 || v.Bool("wrap") || v.Text("board") != "auto" {
		t.Errorf("valores: %v", v)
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
