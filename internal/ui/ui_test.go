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
func text(target canvas.Canvas) string {
	cols, rows := target.Size()
	lines := make([]string, rows)
	for y := range lines {
		var b strings.Builder
		for x := range cols {
			glyph, _, _ := target.At(x, y)
			b.WriteString(glyph)
		}
		lines[y] = b.String()
	}
	return strings.Join(lines, "\n")
}

func match(t *testing.T, target canvas.Canvas, pattern, what string) {
	t.Helper()
	if got := text(target); !regexp.MustCompile(pattern).MatchString(got) {
		t.Errorf("%s: %q não está em\n%s", what, pattern, got)
	}
}

func noEllipsis(t *testing.T, target canvas.Canvas, what string) {
	t.Helper()
	if got := text(target); strings.Contains(got, "…") {
		t.Errorf("%s: texto cortado\n%s", what, got)
	}
}

func TestSmall(t *testing.T) {
	target := newCanvas(t, 40, 12)
	TooSmall(target, 60, 20)
	match(t, target, `Terminal pequeno`, "aviso")
	match(t, target, `Precisa 60x20`, "tamanho necessário")
	match(t, target, `Atual 40x12`, "tamanho atual")
	match(t, target, `q sair`, "saída")
}

func TestCountdownBox(t *testing.T) {
	target := newCanvas(t, 40, 10)
	CountdownBox(target, Area{}, 3, true)
	match(t, target, `Começa em 3`, "início")
	target.Clear()
	CountdownBox(target, Area{}, 2, false)
	match(t, target, `Retoma em 2`, "retomada")
}

func TestBoxInShiftedArea(t *testing.T) {
	target := newCanvas(t, 80, 24)
	CountdownBox(target, Area{X: 15, Width: 20}, 2, true)
	var left, right int
	for line := range strings.SplitSeq(text(target), "\n") {
		if !strings.Contains(line, "Começa em 2") {
			continue
		}
		runes := []rune(line)
		for x, letter := range runes {
			if letter == '│' {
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
	target.Clear()
	PauseBox(target, Area{X: 15, Width: 20}, false)
	match(t, target, `p/<space> +Voltar`, "retomada na pausa estreita")
	match(t, target, `q +Sair`, "saída na pausa estreita")
}

// o menor terminal: 12 linhas, com um tabuleiro de 20 colunas
func smallest(t *testing.T) (canvas.Canvas, Area) {
	t.Helper()
	return newCanvas(t, 22, 12), Area{X: 1, Width: 20}
}

func TestHelpBox(t *testing.T) {
	target, area := smallest(t)
	HelpBox(target, area)
	match(t, target, `wasd +mover[\s\S]*<space> +pausa`, "duas colunas")
	match(t, target, `\?/Esc +fecha`, "como fechar")
	match(t, target, "\n {22}$", "rodapé livre")
	noEllipsis(t, target, "ajuda")
}

func TestPauseAndQuitBoxes(t *testing.T) {
	target, area := smallest(t)
	PauseBox(target, area, true)
	match(t, target, `Sem foco[\s\S]*Volte ao[\s\S]*p/<space> +Voltar[\s\S]*c +Config[\s\S]*\? +Atalhos[\s\S]*q +Sair`, "pausa por foco")
	noEllipsis(t, target, "pausa por foco")

	target.Clear()
	QuitBox(target, area, 12, true)
	match(t, target, `Sair\?[\s\S]*12 pontos serão[\s\S]*salvos\.[\s\S]*Enter +Sair[\s\S]*Esc +Voltar[\s\S]*p/<space> +Voltar`, "confirmação")
	noEllipsis(t, target, "confirmação")

	target.Clear()
	QuitBox(target, area, 0, true)
	if strings.Contains(text(target), "pontos") {
		t.Error("sem pontos, a confirmação não deve mostrá-los")
	}
}

func TestGameOver(t *testing.T) {
	target := newCanvas(t, 60, 30)
	target.Text(0, 0, "Top 10", tcell.StyleDefault)
	GameOver(target, Area{X: 4, Width: 20}, Result{Score: 7, NewBest: true})
	match(t, target, `^Top 10`, "preserva o que estava atrás")
	match(t, target, `G A M E[\s\S]*O V E R[\s\S]*Pontos 7[\s\S]*Novo recorde[\s\S]*r +Recomeçar[\s\S]*q +Sair`, "resultado")

	red := false
	cols, rows := target.Size()
	for y := range rows {
		for x := range cols {
			if _, style, _ := target.At(x, y); style == lost {
				red = true
			}
		}
	}
	if !red {
		t.Error("derrota sem destaque em vermelho")
	}
}

func TestGameOverInSmallestTerminal(t *testing.T) {
	target, area := smallest(t)
	GameOver(target, area, Result{Score: 42})
	match(t, target, `G A M E[\s\S]*O V E R[\s\S]*Pontos 42[\s\S]*r +Recomeçar[\s\S]*q +Sair`, "resultado")
	noEllipsis(t, target, "resultado")

	target.Clear()
	GameOver(target, area, Result{Won: true})
	match(t, target, `Vitória`, "vitória")
}

func TestGameOverShrinks(t *testing.T) {
	for _, tc := range []struct {
		rows    int
		present string
		absent  string
	}{
		{6, `Game over[\s\S]*Pontos 5[\s\S]*r +Recomeçar[\s\S]*q +Sair`, "G A M E"},
		{5, `Game over[\s\S]*Pontos 5[\s\S]*r +Recomeçar[\s\S]*q +Sair`, "Novo recorde"},
		{4, `Game over[\s\S]*r +Recomeçar[\s\S]*q +Sair`, "Pontos"},
		{3, `r q`, "Recomeçar"},
	} {
		target := newCanvas(t, 22, tc.rows)
		GameOver(target, Area{}, Result{Score: 5, NewBest: true})
		match(t, target, tc.present, "tela baixa")
		if strings.Contains(text(target), tc.absent) {
			t.Errorf("%d linhas: sobrou %q\n%s", tc.rows, tc.absent, text(target))
		}
	}
}

func TestTinyScreensDoNotPanic(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {2, 2}, {5, 1}, {1, 5}, {3, 3}} {
		target := newCanvas(t, size[0], size[1])
		for _, area := range []Area{{}, {X: 0, Width: 1}} {
			PauseBox(target, area, true)
			CountdownBox(target, area, 3, true)
			HelpBox(target, area)
			QuitBox(target, area, 1, false)
			GameOver(target, area, Result{})
		}
		TooSmall(target, 22, 12)
		Menu(target, "games", []Item{{"snake", "cobrinha"}}, 0)
	}
}

func TestMenu(t *testing.T) {
	target := newCanvas(t, 60, 12)
	Menu(target, "games", []Item{{"snake", "cobrinha"}, {"outro", ""}}, 1)
	match(t, target, `games[\s\S]*snake +cobrinha[\s\S]*outro[\s\S]*↑↓ escolhe +Enter/→ joga +1-9 direto +q/Esc sai`, "itens")

	selected := 0
	cols, rows := target.Size()
	for y := range rows {
		for x := range cols {
			if _, style, _ := target.At(x, y); style == Selected {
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
