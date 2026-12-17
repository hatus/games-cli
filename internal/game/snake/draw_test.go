package snake

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/screentest"
)

// rows são as linhas da tela como texto; a segunda coluna de um glifo largo
// (🍎, 👑) não conta.
func rows(target canvas.Canvas) []string {
	cols, height := target.Size()
	lines := make([]string, height)
	for y := range height {
		var line strings.Builder
		for x := 0; x < cols; x++ {
			glyph, _, width := target.At(x, y)
			line.WriteString(glyph)
			if width == 2 {
				x++
			}
		}
		lines[y] = line.String()
	}
	return lines
}

// drawn desenha g numa tela de cols x rows.
func drawn(t *testing.T, game *Game, top []Top, cols, rowCount int) []string {
	t.Helper()
	_, screen := screentest.New(t, cols, rowCount)
	target := canvas.New(screen)
	drawGame(target, game, top)
	return rows(target)
}

// column é a posição de sub em line, em caracteres.
func column(line, sub string) int {
	return utf8.RuneCountInString(line[:strings.Index(line, sub)])
}

func withLines(lines []string, match string) []string {
	var found []string
	for _, line := range lines {
		if strings.Contains(line, match) {
			found = append(found, line)
		}
	}
	return found
}

func TestDrawPanel(t *testing.T) {
	game := newGame(func(o *Options) { o.Width, o.Height = 10, 20 })
	game.fruits = 20
	all := strings.Join(drawn(t, game, nil, 80, 24), "\n")
	for _, want := range []string{"Nível 3", "├", "Top 10", "? atalhos", "Recordes indisponíveis", "🍎", " ·"} {
		if !strings.Contains(all, want) {
			t.Errorf("o painel não tem %q", want)
		}
	}
	for _, unwanted := range []string{"Pontos", "Velocidade"} {
		if strings.Contains(all, unwanted) {
			t.Errorf("o painel não deveria ter %q", unwanted)
		}
	}
	if got := drawn(t, game, []Top{}, 80, 24); !strings.Contains(strings.Join(got, "\n"), "Sem recordes") {
		t.Error("ranking vazio não diz 'Sem recordes'")
	}
}

func TestDrawTop(t *testing.T) {
	game := newGame(func(o *Options) { o.Width, o.Height = 10, 20 })
	top := []Top{{20, "15/01/26 16:20"}, {1000, "16/01/26 16:20"}}
	ranked := withLines(drawn(t, game, top, 80, 24), "/01/26")
	if len(ranked) != 2 {
		t.Fatalf("%d linhas de ranking, esperava 2", len(ranked))
	}
	if !strings.Contains(ranked[0], "1. 20 👑") {
		t.Errorf("a coroa acompanha a primeira pontuação: %q", ranked[0])
	}
	if strings.Contains(ranked[1], "👑") {
		t.Errorf("só a primeira pontuação tem coroa: %q", ranked[1])
	}
	if !strings.Contains(ranked[1], "16:20 │") {
		t.Errorf("a data termina com margem antes da borda: %q", ranked[1])
	}
	// as datas ficam na mesma coluna com pontuações de larguras diferentes; a
	// coroa ocupa duas colunas, mas é um caractere só
	first := column(strings.Replace(ranked[0], "👑", "👑 ", 1), "15/01/26")
	second := column(ranked[1], "16/01/26")
	if first != second {
		t.Errorf("datas desalinhadas: coluna %d e %d", first, second)
	}
}

func TestDrawTopEdges(t *testing.T) {
	game := newGame(func(o *Options) { o.Width, o.Height = 10, 20 })
	for _, tc := range []struct {
		name string
		top  []Top
		want string
	}{
		{"seis dígitos", []Top{{123456, "15/01/26 16:20"}}, "123456👑 15/01/26 16:20 │"},
		{"mais de seis dígitos", []Top{{1234567, "15/01/26 16:20"}}, "1. 12345…👑 15/01/26 16:20 │"},
		{"sem data", []Top{{3, ""}}, "1. 3 👑"},
	} {
		if all := strings.Join(drawn(t, game, tc.top, 80, 24), "\n"); !strings.Contains(all, tc.want) {
			t.Errorf("%s: não achei %q em\n%s", tc.name, tc.want, all)
		}
	}
	full := make([]Top, topRows)
	for i := range full {
		full[i] = Top{100 - i, "15/01/26 16:20"}
	}
	game = newGame(func(o *Options) { o.Width, o.Height = 10, 20 })
	lines := drawn(t, game, full, 80, 24)
	if got := len(withLines(lines, "15/01/26")); got != topRows {
		t.Errorf("%d linhas de ranking em 80x24, esperava %d", got, topRows)
	}
	if !strings.Contains(lines[len(lines)-1], "? atalhos   c config   q sair") {
		t.Errorf("atalhos no rodapé: %q", lines[len(lines)-1])
	}
}

func TestDrawBigScore(t *testing.T) {
	game := newGame(func(o *Options) { o.Width, o.Height = 10, 16 })
	game.score = 2
	lines := drawn(t, game, []Top{}, 80, 24)
	boardY := (24-20)/2 + 1
	scoreX := 14 + 21 + 1 + (29-3)/2
	var glyphs []string
	for y := boardY + 2; y <= boardY+6; y++ {
		glyphs = append(glyphs, string([]rune(lines[y])[scoreX:scoreX+3]))
	}
	want := []string{"███", "  █", "███", "█  ", "███"}
	for i := range want {
		if glyphs[i] != want[i] {
			t.Fatalf("pontuação 2: %q, esperava %q", glyphs, want)
		}
	}
	// espaço acima e abaixo dos algarismos
	if above, below := []rune(lines[boardY+1])[scoreX], []rune(lines[boardY+7])[scoreX]; above != ' ' || below != ' ' {
		t.Errorf("sem espaço acima e abaixo da pontuação: %q %q", above, below)
	}
	if !strings.Contains(lines[boardY+8], "x🍎 0 │") {
		t.Errorf("o contador de frutas começa em zero: %q", lines[boardY+8])
	}
	game.fruits = 10
	if got := drawn(t, game, []Top{}, 80, 24)[boardY+8]; !strings.Contains(got, "x🍎 10 │") {
		t.Errorf("o contador acompanha as frutas: %q", got)
	}
}

func TestDrawNarrow(t *testing.T) {
	game := newGame()
	game.score, game.fruits = 150, 100
	lines := drawn(t, game, nil, 22, 12)
	if len(withLines(lines, "Nível 11  150")) != 1 {
		t.Errorf("nível e pontos separados no layout estreito:\n%s", strings.Join(lines, "\n"))
	}
	if len(withLines(lines, "q sair")) != 1 {
		t.Error("saída visível na largura mínima")
	}
	if strings.Contains(strings.Join(lines, ""), "Top 10") {
		t.Error("layout estreito não mostra o ranking")
	}
}

func TestDrawBoard(t *testing.T) {
	game := newGame(func(o *Options) { o.Width, o.Height = 10, 8 })
	lines := drawn(t, game, nil, 22, 12)
	head := game.Body()[0]
	boardY := 1 // a tela de 12 linhas é do tamanho do tabuleiro: só o cabeçalho acima
	got := []rune(lines[boardY+1+head.Y])[1+2*head.X : 1+2*head.X+2]
	if string(got) != "██" {
		t.Errorf("a cabeça usa blocos: %q", string(got))
	}
}
