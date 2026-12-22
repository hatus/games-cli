// Package snapshot compara a tela simulada, com texto e estilos, com a captura
// guardada em testdata. Só para os testes. UPDATE_SNAPSHOTS=1 regrava.
package snapshot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3/vt"
)

const stylesMark = "--- estilos\n"

const marks = ".abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// Env fixa as variáveis que o tcell lê, para a captura não depender do
// terminal de quem roda. Chamar antes de criar a tela.
func Env(t testing.TB) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	for _, name := range []string{"COLORTERM", "TERM_PROGRAM", "NO_COLOR", "LINES", "COLUMNS"} {
		t.Setenv(name, "")
	}
}

// Take descreve a tela: o texto, o estilo de cada célula como uma letra e a
// legenda das letras, na ordem em que aparecem.
func Take(term vt.MockTerm, cols, rows int) string {
	_ = term.Drain()
	var text, styles, legend strings.Builder
	seen := map[string]byte{}
	for y := range rows {
		wide := false // a coluna seguinte a um glifo largo fica vazia
		for x := range cols {
			cell := term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)})
			switch {
			case cell.C != "":
				text.WriteString(cell.C)
			case !wide: // branco nunca pintado: ocupa a coluna como um espaço
				text.WriteString(" ")
			}
			wide = cell.W == 2
			style := fmt.Sprintf("fg=%v bg=%v attr=%v", cell.S.Fg(), cell.S.Bg(), cell.S.Attr())
			mark, ok := seen[style]
			if !ok {
				mark = marks[len(seen)%len(marks)]
				seen[style] = mark
				fmt.Fprintf(&legend, "%c %s\n", mark, style)
			}
			styles.WriteByte(mark)
		}
		text.WriteString("\n")
		styles.WriteString("\n")
	}
	return text.String() + stylesMark + styles.String() + legend.String()
}

// Assert compara a tela com testdata/<name>.golden.
func Assert(t testing.TB, term vt.MockTerm, cols, rows int, name string) {
	t.Helper()
	got := Take(term, cols, rows)
	path := filepath.Join("testdata", name+".golden")
	if os.Getenv("UPDATE_SNAPSHOTS") != "" {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // caminho fixo do teste
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("tela diferente de %s:\n%s", path, got)
	}
}
