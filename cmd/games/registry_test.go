package main

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
)

func TestBuiltinGamesAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, registered := range builtinGames() {
		if !namePattern.MatchString(registered.Name) {
			t.Errorf("nome de jogo inválido %q", registered.Name)
		}
		if slices.Contains(reserved, registered.Name) {
			t.Errorf("%q é um subcomando do games", registered.Name)
		}
		if seen[registered.Name] {
			t.Errorf("jogo %q repetido", registered.Name)
		}
		seen[registered.Name] = true
		if registered.Description == "" || registered.Play == nil {
			t.Errorf("%q sem descrição ou sem Play", registered.Name)
		}
	}
	if len(seen) == 0 {
		t.Error("nenhum jogo")
	}
}

func TestRegistryListCleansDescriptionAndSorts(t *testing.T) {
	reg := newRegistry(
		game.Game{Name: "zeta", Description: "a\tb\nc\x00d"},
		game.Game{Name: "alfa", Description: "um"},
	)
	want := "alfa\tum\nzeta\ta b c d\n"
	if got := reg.list(); got != want {
		t.Errorf("list: %q, esperava %q", got, want)
	}
	if _, ok := reg.find("alfa"); !ok {
		t.Error("find não achou alfa")
	}
	if _, ok := reg.find("nada"); ok {
		t.Error("find achou um jogo que não existe")
	}
}

// flatKeys devolve as chaves de um YAML como caminhos pontuados.
func flatKeys(t *testing.T, data []byte) []string {
	t.Helper()
	var tree map[string]any
	if err := yaml.Unmarshal(data, &tree); err != nil {
		t.Fatal(err)
	}
	var keys []string
	var walk func(prefix string, node map[string]any)
	walk = func(prefix string, node map[string]any) {
		for k, v := range node {
			if child, ok := v.(map[string]any); ok {
				walk(prefix+k+".", child)
			} else {
				keys = append(keys, prefix+k)
			}
		}
	}
	walk("", tree)
	slices.Sort(keys)
	return keys
}

// Os conf/*.yaml.example têm as chaves do schema, com os valores padrão: um
// exemplo desatualizado ensinaria errado.
func TestExampleConfigsMatchSchemas(t *testing.T) {
	confDir := filepath.Join("..", "..", "conf")
	type target struct {
		name   string // games.yaml.example é o dos jogos todos
		game   string
		schema []config.Field
	}
	targets := []target{{name: "games"}}
	for _, registered := range builtinGames() {
		targets = append(targets, target{registered.Name, registered.Name, registered.Schema})
	}
	examples, err := filepath.Glob(filepath.Join(confDir, "*.yaml.example"))
	if err != nil {
		t.Fatal(err)
	}
	if len(examples) != len(targets) {
		t.Errorf("%d exemplos em conf/, esperava %d (um por jogo, mais games.yaml.example)", len(examples), len(targets))
	}
	for _, tg := range targets {
		t.Run(tg.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(confDir, tg.name+".yaml.example"))
			if err != nil {
				t.Fatal(err)
			}
			fields := config.Common
			if tg.game != "" {
				fields = tg.schema
			}
			var want []string
			for _, field := range fields {
				want = append(want, field.Key)
			}
			slices.Sort(want)
			if got := flatKeys(t, data); !slices.Equal(got, want) {
				t.Errorf("chaves do exemplo %v, do schema %v", got, want)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, tg.name+".yaml"), data, 0o600); err != nil {
				t.Fatal(err)
			}
			loaded, warnings := config.Load(dir, tg.game, tg.schema)
			if len(warnings) > 0 {
				t.Errorf("avisos ao ler o exemplo: %v", warnings)
			}
			defaults, _ := config.Load("", tg.game, tg.schema)
			if !reflect.DeepEqual(loaded, defaults) {
				t.Errorf("valores do exemplo diferem dos padrões:\n%v\n%v", sortedPairs(loaded), sortedPairs(defaults))
			}
		})
	}
}

func sortedPairs(v config.Values) []string {
	var pairs []string
	for _, k := range slices.Sorted(maps.Keys(v)) {
		pairs = append(pairs, k+"="+strings.TrimSpace(formatValue(v[k])))
	}
	return pairs
}

func formatValue(v any) string {
	data, _ := yaml.Marshal(v)
	return string(data)
}

func TestCommandsAreReserved(t *testing.T) {
	for name := range commands {
		if namePattern.MatchString(name) && !slices.Contains(reserved, name) {
			t.Errorf("%q é um subcomando fora de reserved", name)
		}
	}
}

// As duas limpezas de texto de fora: a de uma linha (controlChars) e a de
// mensagem (unsafeInMessage), que preserva TAB e quebra de linha.
func TestControlCharsPolicies(t *testing.T) {
	cases := []struct{ name, text, line, message string }{
		{"acentos", "ação pão", "ação pão", "ação pão"},
		{"escape", "a\x1b[31mb", "a [31mb", "a [31mb"},
		{"título da janela", "a\x1b]0;x\x07b", "a ]0;x b", "a ]0;x b"},
		{"CSI de 8 bits", "a\u009b31mb", "a 31mb", "a 31mb"},
		{"DEL", "a\x7fb", "a b", "a b"},
		{"sequência vira um espaço", "a\x00\x01\x02b", "a b", "a b"},
		{"TAB e quebra de linha", "a\tb\nc", "a b c", "a\tb\nc"},
		{"retorno de carro", "a\rb", "a b", "a b"},
	}
	for _, testCase := range cases {
		if got := controlChars.ReplaceAllString(testCase.text, " "); got != testCase.line {
			t.Errorf("%s: linha = %q, esperava %q", testCase.name, got, testCase.line)
		}
		if got := unsafeInMessage.ReplaceAllString(testCase.text, " "); got != testCase.message {
			t.Errorf("%s: mensagem = %q, esperava %q", testCase.name, got, testCase.message)
		}
	}
}
