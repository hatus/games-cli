package snake

import (
	"slices"
	"testing"
)

// first é um sorteio que sempre escolhe a primeira célula livre.
func first(int) int { return 0 }

// newGame é o tabuleiro 10x8 dos testes; edit ajusta as opções.
func newGame(edit ...func(*Options)) *Game {
	o := Options{Width: 10, Height: 8, Rand: first}
	for _, f := range edit {
		f(&o)
	}
	return New(o)
}

func check[T comparable](t *testing.T, got, want T, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, esperava %v", what, got, want)
	}
}

func checkBody(t *testing.T, g *Game, what string, want ...Point) {
	t.Helper()
	if !slices.Equal(g.Body(), want) {
		t.Errorf("%s: %v, esperava %v", what, g.Body(), want)
	}
}

func fruitAt(g *Game, x, y int) { g.fruit, g.hasFruit = Point{x, y}, true }

func TestStartAndMove(t *testing.T) {
	g := newGame()
	checkBody(t, g, "começa no meio, para a direita", Point{5, 4}, Point{4, 4}, Point{3, 4})
	fruit, _ := g.Fruit()
	check(t, fruit, Point{0, 0}, "fruta na primeira célula livre")
	check(t, g.Step(), Moved, "anda")
	checkBody(t, g, "cabeça avançou, cauda acompanhou", Point{6, 4}, Point{5, 4}, Point{4, 4})
}

func TestTurnQueue(t *testing.T) {
	g := newGame()
	g.Turn(Left)
	g.Step()
	check(t, g.Direction(), Right, "inverter sobre o corpo é ignorado")
	g.Turn(Up)
	g.Turn(Left)
	g.Turn(Down)
	g.Step()
	check(t, g.Direction(), Up, "primeira virada da fila")
	g.Step()
	check(t, g.Direction(), Left, "segunda virada no passo seguinte")
	g.Step()
	check(t, g.Direction(), Left, "terceira virada (além de 2) descartada")

	g = newGame()
	g.Turn(Up)
	g.Turn(Up)
	g.Turn(Left)
	g.Step()
	g.Step()
	check(t, g.Direction(), Left, "virada repetida não ocupa a fila")
}

func TestWall(t *testing.T) {
	g := newGame()
	var r Result
	for range 5 {
		r = g.Step()
	}
	check(t, r, Died, "bater na parede mata")
	check(t, g.Step(), Died, "morta não anda")
}

func TestWrap(t *testing.T) {
	wrap := func(o *Options) { o.Wrap = true }
	g := newGame(wrap)
	for range 5 {
		check(t, g.Step(), Moved, "wrap: atravessa a parede")
	}
	check(t, g.Body()[0], Point{0, 4}, "sai do outro lado")

	// pela esquerda e por cima a coordenada fica negativa antes de dar a volta
	g = newGame(wrap)
	g.body, g.dir = []Point{{0, 0}, {1, 0}, {2, 0}}, Left
	g.Step()
	check(t, g.Body()[0], Point{9, 0}, "sai pela direita")
	g.Turn(Up)
	g.Step()
	check(t, g.Body()[0], Point{9, 7}, "sai por baixo")
}

func TestEat(t *testing.T) {
	g := newGame()
	fruitAt(g, 6, 4)
	check(t, g.Step(), Ate, "comeu")
	check(t, len(g.Body()), 4, "cresceu")
	check(t, g.Score(), 1, "um ponto")
	fruit, _ := g.Fruit()
	check(t, fruit, Point{0, 0}, "nova fruta")
}

func TestBody(t *testing.T) {
	g := newGame()
	g.body, g.dir = []Point{{2, 2}, {3, 2}, {3, 3}, {2, 3}, {1, 3}}, Down
	fruitAt(g, 9, 7)
	check(t, g.Step(), Died, "bateu no corpo")

	g = newGame()
	g.body, g.dir = []Point{{2, 2}, {3, 2}, {3, 3}, {2, 3}}, Down
	fruitAt(g, 9, 7)
	check(t, g.Step(), Moved, "entrou na célula que a cauda deixou")
}

func TestFullBoardWins(t *testing.T) {
	g := New(Options{Width: 4, Height: 1, Rand: first})
	g.body = []Point{{2, 0}, {1, 0}, {0, 0}}
	fruitAt(g, 3, 0)
	check(t, g.Step(), Won, "comeu a última célula livre")
	check(t, g.Step(), Won, "vencida não anda")
	_, ok := g.Fruit()
	check(t, ok, false, "sem fruta no tabuleiro cheio")
}

func TestDefaultLevels(t *testing.T) {
	cases := []struct{ fruits, level, speed int }{
		{0, 1, 8}, {9, 1, 8}, {10, 2, 9}, {70, 8, 15}, {200, 21, 15},
	}
	g := newGame()
	for _, c := range cases {
		g.fruits = c.fruits
		check(t, g.Level(), c.level, "nível")
		check(t, g.Speed(), c.speed, "velocidade")
	}
}

// Cada fruta vale o nível em que foi comida.
func TestFruitValue(t *testing.T) {
	g := New(Options{Width: 200, Height: 1, Rand: first})
	g.body = []Point{{2, 0}, {1, 0}, {0, 0}}
	want := map[int]int{1: 1, 10: 10, 11: 12, 20: 30, 30: 60}
	for n := 1; n <= 30; n++ {
		fruitAt(g, g.Body()[0].X+1, 0)
		g.Step()
		if score, ok := want[n]; ok {
			check(t, g.Score(), score, "pontos")
		}
	}
	check(t, g.Level(), 4, "30 frutas: nível 4")
}

func TestConfiguredLevels(t *testing.T) {
	cases := []struct {
		name                     string
		speed                    Speed
		levels                   Levels
		fruits, level, wantSpeed int
	}{
		{"levels.fruits 3 e speed_step 2", Speed{5, 10}, Levels{3, 2}, 3, 2, 7},
		{"teto da config", Speed{5, 10}, Levels{3, 2}, 30, 11, 10},
		{"max abaixo de start", Speed{8, 5}, DefaultLevels, 50, 6, 8},
		{"speed_step 0", DefaultSpeed, Levels{10, 0}, 50, 6, 8},
	}
	for _, c := range cases {
		g := newGame(func(o *Options) { o.Speed, o.Levels = c.speed, c.levels })
		g.fruits = c.fruits
		check(t, g.Level(), c.level, c.name+": nível")
		check(t, g.Speed(), c.wantSpeed, c.name+": velocidade")
	}
}

func TestRandPicksTheCell(t *testing.T) {
	var asked []int
	g := newGame(func(o *Options) {
		o.Rand = func(n int) int { asked = append(asked, n); return n - 1 }
	})
	check(t, asked[0], 80-3, "sorteio recebe o número de células livres")
	fruit, _ := g.Fruit()
	check(t, fruit, Point{9, 7}, "escolhe a última livre")
}

func TestBoardSize(t *testing.T) {
	def := DefaultAutoWidth
	cases := []struct {
		name       string
		board      string
		rows, cols int
		aw         AutoWidth
		w, h       int
		ok         bool
	}{
		{"LxA fixo", "30x20", 10, 10, def, 30, 20, true},
		{"fixo abaixo do mínimo", "2x3", 10, 10, def, 10, 8, true},
		{"altura da janela, largura = metade", "auto", 24, 80, def, 10, 20, true},
		{"retrato numa janela larga", "auto", 40, 200, def, 18, 36, true},
		{"largura para no max", "auto", 60, 200, def, 20, 56, true},
		{"largura não fica abaixo do min", "auto", 14, 200, def, 10, 10, true},
		{"metade arredonda para cima", "auto", 29, 200, def, 13, 25, true},
		{"min/max da config", "auto", 40, 200, AutoWidth{12, 14}, 14, 36, true},
		{"max abaixo do min vale o min", "auto", 40, 200, AutoWidth{15, 12}, 15, 36, true},
		{"janela estreita limita a largura", "auto", 40, 30, def, 14, 36, true},
		{"estreita demais para o min", "auto", 40, 20, def, 0, 0, false},
		{"sem espaço para o mínimo", "auto", 10, 20, def, 0, 0, false},
		{"janela sem linhas", "auto", 0, 0, def, 0, 0, false},
	}
	for _, c := range cases {
		w, h, ok := BoardSize(c.board, c.rows, c.cols, c.aw)
		if w != c.w || h != c.h || ok != c.ok {
			t.Errorf("%s: %dx%d %v, esperava %dx%d %v", c.name, w, h, ok, c.w, c.h, c.ok)
		}
	}
}

func TestNeed(t *testing.T) {
	cols, rows := Need(39, 20)
	check(t, cols, 80, "colunas")
	check(t, rows, 24, "linhas")
}
