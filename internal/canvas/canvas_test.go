package canvas

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/hatus/games-cli/internal/screentest"
)

const apple = "🍎"

// shown é a primeira linha como o terminal a mostra, uma célula por colchete.
func shown(t *testing.T, term vt.MockTerm, screen tcell.Screen) string {
	t.Helper()
	if err := term.Drain(); err != nil {
		t.Fatal(err)
	}
	cols, _ := screen.Size()
	var b strings.Builder
	for x := range cols {
		b.WriteString("[" + string(term.GetCell(vt.Coord{X: vt.Col(x)}).C) + "]")
	}
	return b.String()
}

func fruit(target Canvas) {
	target.Clear()
	target.Text(0, 0, "abcdefgh", tcell.StyleDefault)
	target.Wide(2, 0, apple, tcell.StyleDefault)
}

func TestBoxOverWideGlyph(t *testing.T) {
	want := map[int]string{
		1: "[a][#][#][ ][e][f][g][h]",
		2: "[a][b][#][#][e][f][g][h]",
		3: "[a][b][ ][#][#][f][g][h]",
		4: "[a][b][" + apple + "][][#][#][g][h]",
	}
	for x := 1; x <= 4; x++ {
		term, screen := screentest.New(t, 8, 1)
		target := New(screen)
		fruit(target)
		screen.Show()
		first := shown(t, term, screen)

		fruit(target)
		target.Text(x, 0, "##", tcell.StyleDefault)
		screen.Show()
		open := shown(t, term, screen)
		screen.Sync()
		if full := shown(t, term, screen); open != want[x] || full != want[x] {
			t.Errorf("x=%d: aberta %s, redesenho %s, quero %s", x, open, full, want[x])
		}

		fruit(target)
		screen.Show()
		if closed := shown(t, term, screen); closed != first {
			t.Errorf("x=%d: fechada %s, quero %s", x, closed, first)
		}
	}
}

func TestWideOverWide(t *testing.T) {
	for _, tc := range []struct {
		name  string
		x     int
		cells string
	}{
		{"uma coluna antes", 2, "[ ][ ][" + apple + "][][ ][ ]"},
		{"uma coluna depois", 4, "[ ][ ][ ][ ][" + apple + "][]"},
		{"no mesmo lugar", 3, "[ ][ ][ ][" + apple + "][][ ]"},
	} {
		term, screen := screentest.New(t, 6, 1)
		target := New(screen)
		target.Wide(3, 0, apple, tcell.StyleDefault)
		target.Wide(tc.x, 0, apple, tcell.StyleDefault)
		screen.Show()
		if got := shown(t, term, screen); got != tc.cells {
			t.Errorf("%s: %s, quero %s", tc.name, got, tc.cells)
		}
	}
}

func TestWideInLastColumnBecomesSpace(t *testing.T) {
	_, screen := screentest.New(t, 3, 2)
	target := New(screen)
	target.Text(0, 0, "abc", tcell.StyleDefault)
	target.Wide(2, 0, apple, tcell.StyleDefault)
	if glyph, _, width := target.At(2, 0); glyph != " " || width != 1 {
		t.Errorf("última coluna = %q (largura %d), quero um espaço", glyph, width)
	}
}

func TestOutsideIsIgnored(t *testing.T) {
	_, screen := screentest.New(t, 4, 2)
	target := New(screen)
	target.Wide(2, 0, apple, tcell.StyleDefault)
	target.Text(3, 1, "xyz", tcell.StyleDefault)
	target.Put(-1, 0, "n", tcell.StyleDefault)
	target.Put(4, 0, "n", tcell.StyleDefault)
	target.Put(0, 2, "n", tcell.StyleDefault)
	target.Wide(-1, 0, apple, tcell.StyleDefault)
	if glyph, _, _ := target.At(3, 1); glyph != "x" {
		t.Errorf("texto na borda = %q, quero x", glyph)
	}
	if glyph, _, _ := target.At(2, 0); glyph != apple {
		t.Errorf("escrita fora da tela mexeu no glifo: %q", glyph)
	}
}

// a cor de uma célula não vaza para quem desenha por cima com o estilo padrão
func TestDefaultStyleDoesNotInheritColor(t *testing.T) {
	_, screen := screentest.New(t, 4, 1)
	target := New(screen)
	red := tcell.StyleDefault.Foreground(tcell.PaletteColor(1)).Background(tcell.PaletteColor(4))
	target.Put(0, 0, "a", red)
	target.Put(0, 0, "b", tcell.StyleDefault)
	if _, style, _ := target.At(0, 0); style != tcell.StyleDefault {
		t.Errorf("estilo herdado: %v", style)
	}
}
