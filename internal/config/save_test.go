package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

var saveSchema = []Field{
	{Key: "board", Kind: String, Default: "auto", Match: regexp.MustCompile(`^(auto|\d+x\d+)$`)},
	{Key: "sound", Kind: Bool, Default: true},
	{Key: "speed.start", Kind: Int, Default: 8, Min: 1, Max: 60},
	{Key: "speed.max", Kind: Int, Default: 15, Min: 1, Max: 60},
}

func TestSave(t *testing.T) {
	for _, tc := range []struct {
		name, before string
		changes      Values
		want         string // vazio: confere só pelo Load
	}{
		{
			"edição cirúrgica mantém comentários, linhas em branco e o resto",
			"# topo\nboard: auto # tamanho\n\nsound: true\nspeed:\n  # início\n  start:   8   # passos\n  max: \"15\"\n",
			Values{"board": "30x20", "speed.start": 12, "speed.max": 20},
			"# topo\nboard: 30x20 # tamanho\n\nsound: true\nspeed:\n  # início\n  start:   12   # passos\n  max: 20\n",
		},
		{"mapa em uma linha", "speed: {start: 8, max: 15}\n", Values{"speed.max": 30}, "speed: {start: 8, max: 30}\n"},
		{"acento antes do valor na mesma linha", "speed: {é: 1, start: 8}\n", Values{"speed.start": 9}, "speed: {é: 1, start: 9}\n"},
		{
			"chave que falta entra no grupo certo",
			"# meu\nspeed:\n  start: 8\n",
			Values{"speed.max": 20, "sound": false},
			"# meu\nspeed:\n  start: 8\n  max: 20\nsound: false\n",
		},
		{"valor com âncora", "speed:\n  start: &v 8\n", Values{"speed.start": 9}, ""},
		{"grupo vazio", "speed:\n", Values{"speed.max": 20}, ""},
		{"valor vazio", "sound:\n", Values{"sound": false}, ""},
		{"arquivo ausente", "", Values{"speed.start": 3}, "speed:\n  start: 3\n"},
		{"só comentários", "# nada ainda\n", Values{"sound": false}, "# nada ainda\nsound: false\n"},
		{"nulo explícito", "~\n", Values{"sound": false}, "sound: false\n"},
		{"nulo com comentário", "~ # vazio\n", Values{"sound": false}, "# vazio\nsound: false\n"},
		{"comentário antes do nulo", "# topo\n~\n", Values{"sound": false}, "# topo\nsound: false\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "conf")
			path := filepath.Join(dir, "x.yaml")
			if tc.before != "" {
				writeYAML(t, path, tc.before)
			}
			if err := Save(dir, "x", saveSchema, tc.changes); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && string(data) != tc.want {
				t.Errorf("gravado %q, esperava %q", data, tc.want)
			}
			values, _ := Load(dir, "x", saveSchema)
			for key, want := range tc.changes {
				if values[key] != want {
					t.Errorf("%s = %v, esperava %v em %q", key, values[key], want, data)
				}
			}
		})
	}
}

func TestSaveRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, before string
		changes      Values
		want         string
	}{
		{"YAML inválido", "a: [\n", Values{"sound": false}, "YAML inválido"},
		{"raiz que não é mapa", "- a\n", Values{"sound": false}, "mapa"},
		{"valor fora do limite", "sound: true\n", Values{"speed.start": 99}, "inválido"},
		{"tipo errado", "sound: true\n", Values{"sound": 1}, "tipo errado"},
		{"chave desconhecida", "sound: true\n", Values{"nada": 1}, "desconhecida"},
		{"vários documentos", "sound: true\n---\nboard: auto\n", Values{"speed.max": 20}, "documento"},
		{"nulo e outro documento", "~\n---\nboard: auto\n", Values{"speed.max": 20}, "documento"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "x.yaml")
			writeYAML(t, path, tc.before)
			err := Save(dir, "x", saveSchema, tc.changes)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("erro %v, esperava %q", err, tc.want)
			}
			if data, _ := os.ReadFile(path); string(data) != tc.before {
				t.Errorf("o arquivo mudou: %q", data)
			}
		})
	}
}

func TestSaveKeepsSymlinkAndMode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "real.yaml")
	writeYAML(t, target, "sound: true\n")
	if err := os.Chmod(target, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "x.yaml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, "x", saveSchema, Values{"sound": false}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("deixou de ser link: %v %v", info.Mode(), err)
	}
	data, _ := os.ReadFile(target)
	info, _ = os.Stat(target)
	if string(data) != "sound: false\n" || info.Mode().Perm() != 0o600 {
		t.Errorf("alvo %q modo %v", data, info.Mode().Perm())
	}
}

func TestSaveReason(t *testing.T) {
	path := func(err error) error { return fmt.Errorf("x.yaml: %w", &os.PathError{Op: "open", Path: "x", Err: err}) }
	for _, tc := range []struct {
		err  error
		want string
	}{
		{path(syscall.EACCES), "permissão negada"},
		{path(syscall.EROFS), "disco somente leitura"},
		{&os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.ENOSPC}, "disco cheio"},
		{path(syscall.EIO), "erro do sistema ao gravar"},
		{fmt.Errorf("x.yaml: %w", errors.New("esperava um mapa")), "esperava um mapa"},
		{errors.New("sem caminho"), "sem caminho"},
	} {
		if got := SaveReason(tc.err); got != tc.want {
			t.Errorf("%v: %q, esperava %q", tc.err, got, tc.want)
		}
	}
}

func writeYAML(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
