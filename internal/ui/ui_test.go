package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/screentest"
)

func newCanvas(t *testing.T, cols, rows int) canvas.Canvas {
	t.Helper()
	_, screen := screentest.New(t, cols, rows)
	return canvas.New(screen)
}

// text é o quadro desenhado, uma linha da tela por linha.
func text(c canvas.Canvas) string {
	cols, rows := c.Size()
	lines := make([]string, rows)
	for y := range lines {
		var b strings.Builder
		for x := range cols {
			glyph, _, _ := c.At(x, y)
			b.WriteString(glyph)
		}
		lines[y] = b.String()
	}
	return strings.Join(lines, "\n")
}

func match(t *testing.T, c canvas.Canvas, pattern, what string) {
	t.Helper()
	if got := text(c); !regexp.MustCompile(pattern).MatchString(got) {
		t.Errorf("%s: %q não está em\n%s", what, pattern, got)
	}
}

func noEllipsis(t *testing.T, c canvas.Canvas, what string) {
	t.Helper()
	if got := text(c); strings.Contains(got, "…") {
		t.Errorf("%s: texto cortado\n%s", what, got)
	}
}

func TestBox(t *testing.T) {
	c := newCanvas(t, 30, 10)
	box(c, Area{}, 2, titled("T", plain("oi")))
	match(t, c, `╭─+╮`, "moldura")
	match(t, c, `│ +oi +│`, "texto centralizado")

	c = newCanvas(t, 20, 10)
	box(c, Area{}, 2, plain("começo de uma linha comprida demais para a tela"))
	match(t, c, `começo.*…`, "linha comprida mantém o começo e perde o fim")
}

func TestSmall(t *testing.T) {
	c := newCanvas(t, 40, 12)
	Small(c, 60, 20)
	match(t, c, `Terminal pequeno`, "aviso")
	match(t, c, `Precisa 60x20`, "tamanho necessário")
	match(t, c, `Atual 40x12`, "tamanho atual")
	match(t, c, `\[q\] Sair`, "saída")
}

func TestCountdownBox(t *testing.T) {
	c := newCanvas(t, 40, 10)
	CountdownBox(c, Area{}, 3, true)
	match(t, c, `Começa em 3`, "início")
	c.Clear()
	CountdownBox(c, Area{}, 2, false)
	match(t, c, `Retoma em 2`, "retomada")
}

func TestBoxInShiftedArea(t *testing.T) {
	c := newCanvas(t, 80, 24)
	CountdownBox(c, Area{X: 15, Width: 20}, 2, true)
	var left, right int
	for line := range strings.SplitSeq(text(c), "\n") {
		if !strings.Contains(line, "Começa em 2") {
			continue
		}
		runes := []rune(line)
		for x, r := range runes {
			if r == '│' {
				if left == 0 {
					left = x
				}
				right = x
			}
		}
	}
	if off := left + right - (2*15 + 20 - 1); off < -1 || off > 1 {
		t.Errorf("contagem descentralizada: bordas em %d e %d", left, right)
	}
	c.Clear()
	PauseBox(c, Area{X: 15, Width: 20}, false)
	match(t, c, `\[p\] Continuar`, "retomada na pausa estreita")
	match(t, c, `\[q\] Sair`, "saída na pausa estreita")
}

// o menor terminal: 12 linhas, com um tabuleiro de 20 colunas
func smallest(t *testing.T) (canvas.Canvas, Area) {
	t.Helper()
	return newCanvas(t, 22, 12), Area{X: 1, Width: 20}
}

func TestHelpBox(t *testing.T) {
	c, area := smallest(t)
	HelpBox(c, area)
	match(t, c, `wasd   mover[\s\S]*espaço pausa`, "duas colunas")
	match(t, c, `\?/Esc  fecha`, "como fechar")
	match(t, c, "\n {22}$", "rodapé livre")
	noEllipsis(t, c, "ajuda")
}

func TestPauseAndQuitBoxes(t *testing.T) {
	c, area := smallest(t)
	PauseBox(c, area, true)
	match(t, c, `Aguarda foco[\s\S]*\[p\] Continuar[\s\S]*\[q\] Sair`, "pausa por foco")
	noEllipsis(t, c, "pausa por foco")

	c.Clear()
	QuitBox(c, area, 12)
	match(t, c, `Sair\?[\s\S]*Pontos 12[\s\S]*\[Enter\] Sair[\s\S]*\[Esc\] Continuar`, "confirmação")
	noEllipsis(t, c, "confirmação")

	c.Clear()
	QuitBox(c, area, 0)
	if strings.Contains(text(c), "Pontos") {
		t.Error("sem pontos, a confirmação não deve mostrá-los")
	}
}

func TestGameOver(t *testing.T) {
	c := newCanvas(t, 60, 30)
	c.Text(0, 0, "Top 10", tcell.StyleDefault)
	GameOver(c, Area{X: 4, Width: 20}, Result{Score: 7, NewBest: true})
	match(t, c, `^Top 10`, "preserva o que estava atrás")
	match(t, c, `G A M E[\s\S]*O V E R[\s\S]*Pontos 7[\s\S]*Novo recorde[\s\S]*\[r\] Recomeçar[\s\S]*\[q\] Sair`, "resultado")

	red := false
	cols, rows := c.Size()
	for y := range rows {
		for x := range cols {
			if _, style, _ := c.At(x, y); style == lost {
				red = true
			}
		}
	}
	if !red {
		t.Error("derrota sem destaque em vermelho")
	}
}

func TestGameOverInSmallestTerminal(t *testing.T) {
	c, area := smallest(t)
	GameOver(c, area, Result{Score: 42})
	match(t, c, `G A M E[\s\S]*O V E R[\s\S]*Pontos 42[\s\S]*\[r\] Recomeçar[\s\S]*\[q\] Sair`, "resultado")
	noEllipsis(t, c, "resultado")

	c.Clear()
	GameOver(c, area, Result{Won: true})
	match(t, c, `Vitória`, "vitória")
}

func TestGameOverShrinks(t *testing.T) {
	for _, tc := range []struct {
		rows    int
		present string
		absent  string
	}{
		{6, `Game over[\s\S]*Pontos 5[\s\S]*\[r\][\s\S]*\[q\]`, "Novo recorde"},
		{5, `Game over[\s\S]*\[r\][\s\S]*\[q\]`, "Pontos"},
		{4, `\[r\][\s\S]*\[q\]`, "Game over"},
		{3, `\[r\] \[q\]`, "Recomeçar"},
	} {
		c := newCanvas(t, 22, tc.rows)
		GameOver(c, Area{}, Result{Score: 5, NewBest: true})
		match(t, c, tc.present, "tela baixa")
		if strings.Contains(text(c), tc.absent) {
			t.Errorf("%d linhas: sobrou %q\n%s", tc.rows, tc.absent, text(c))
		}
	}
}

func TestTinyScreensDoNotPanic(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {2, 2}, {5, 1}, {1, 5}, {3, 3}} {
		c := newCanvas(t, size[0], size[1])
		for _, area := range []Area{{}, {X: 0, Width: 1}} {
			PauseBox(c, area, true)
			CountdownBox(c, area, 3, true)
			HelpBox(c, area)
			QuitBox(c, area, 1)
			GameOver(c, area, Result{})
		}
		Small(c, 22, 12)
		Menu(c, "games", []Item{{"snake", "cobrinha"}}, 0)
	}
}

func TestMenu(t *testing.T) {
	c := newCanvas(t, 60, 12)
	Menu(c, "games", []Item{{"snake", "cobrinha"}, {"outro", ""}}, 1)
	match(t, c, `games[\s\S]*snake +cobrinha[\s\S]*outro[\s\S]*↑↓ escolhe · enter joga · q sai`, "itens")

	selected := 0
	cols, rows := c.Size()
	for y := range rows {
		for x := range cols {
			if _, style, _ := c.At(x, y); style == Selected {
				selected++
			}
		}
	}
	// " %-12s %s " com o detalhe mais longo: a faixa cobre a linha inteira
	if want := len(" snake        cobrinha "); selected != want {
		t.Errorf("faixa do selecionado com %d colunas, quero %d", selected, want)
	}
}

func TestMenuKey(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ev       input.Event
		selected int
		want     int
		choice   Choice
	}{
		{"cima dá a volta", input.Event{Kind: input.Up}, 0, 2, Choosing},
		{"baixo dá a volta", input.Event{Kind: input.Down}, 2, 0, Choosing},
		{"enter", input.Event{Kind: input.Enter}, 1, 1, Chosen},
		{"direita", input.Event{Kind: input.Right}, 1, 1, Chosen},
		{"dígito", input.Event{Kind: input.Char, Rune: '3'}, 0, 2, Chosen},
		{"dígito sem item", input.Event{Kind: input.Char, Rune: '4'}, 1, 1, Choosing},
		{"zero", input.Event{Kind: input.Char, Rune: '0'}, 1, 1, Choosing},
		{"q", input.Event{Kind: input.Quit}, 1, 1, Cancelled},
		{"ctrl+c", input.Event{Kind: input.Interrupt}, 1, 1, Cancelled},
		{"esc", input.Event{Kind: input.Esc}, 1, 1, Cancelled},
		{"eof", input.Event{Kind: input.EOF}, 1, 1, Cancelled},
		{"outro", input.Event{Kind: input.Help}, 1, 1, Choosing},
	} {
		got, choice := MenuKey(tc.ev, tc.selected, 3)
		if got != tc.want || choice != tc.choice {
			t.Errorf("%s: %d e %d, quero %d e %d", tc.name, got, choice, tc.want, tc.choice)
		}
	}
}
