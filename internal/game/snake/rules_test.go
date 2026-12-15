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
	for _, adjust := range edit {
		adjust(&o)
	}
	return New(o)
}

func check[T comparable](t *testing.T, got, want T, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, esperava %v", what, got, want)
	}
}

func checkBody(t *testing.T, game *Game, what string, want ...Point) {
	t.Helper()
	if !slices.Equal(game.Body(), want) {
		t.Errorf("%s: %v, esperava %v", what, game.Body(), want)
	}
}

func fruitAt(game *Game, x, y int) { game.fruit, game.hasFruit = Point{x, y}, true }

func TestStartAndMove(t *testing.T) {
	game := newGame()
	checkBody(t, game, "começa no meio, para a direita", Point{5, 4}, Point{4, 4}, Point{3, 4})
	fruit, _ := game.Fruit()
	check(t, fruit, Point{0, 0}, "fruta na primeira célula livre")
	check(t, game.Step(), Moved, "anda")
	checkBody(t, game, "cabeça avançou, cauda acompanhou", Point{6, 4}, Point{5, 4}, Point{4, 4})
}

func TestTurnQueue(t *testing.T) {
	game := newGame()
	game.Turn(Left)
	game.Step()
	check(t, game.Direction(), Right, "inverter sobre o corpo é ignorado")
	game.Turn(Up)
	game.Turn(Left)
	game.Turn(Down)
	game.Step()
	check(t, game.Direction(), Up, "primeira virada da fila")
	game.Step()
	check(t, game.Direction(), Left, "segunda virada no passo seguinte")
	game.Step()
	check(t, game.Direction(), Left, "terceira virada (além de 2) descartada")

	game = newGame()
	game.Turn(Up)
	game.Turn(Up)
	game.Turn(Left)
	game.Step()
	game.Step()
	check(t, game.Direction(), Left, "virada repetida não ocupa a fila")
}

func TestWall(t *testing.T) {
	game := newGame()
	var result Result
	for range 5 {
		result = game.Step()
	}
	check(t, result, Died, "bater na parede mata")
	check(t, game.Step(), Died, "morta não anda")
}

func TestWrap(t *testing.T) {
	wrap := func(o *Options) { o.Wrap = true }
	game := newGame(wrap)
	for range 5 {
		check(t, game.Step(), Moved, "wrap: atravessa a parede")
	}
	check(t, game.Body()[0], Point{0, 4}, "sai do outro lado")

	// pela esquerda e por cima a coordenada fica negativa antes de dar a volta
	game = newGame(wrap)
	game.body, game.dir = []Point{{0, 0}, {1, 0}, {2, 0}}, Left
	game.Step()
	check(t, game.Body()[0], Point{9, 0}, "sai pela direita")
	game.Turn(Up)
	game.Step()
	check(t, game.Body()[0], Point{9, 7}, "sai por baixo")
}

func TestEat(t *testing.T) {
	game := newGame()
	fruitAt(game, 6, 4)
	check(t, game.Step(), Ate, "comeu")
	check(t, len(game.Body()), 4, "cresceu")
	check(t, game.Score(), 1, "um ponto")
	fruit, _ := game.Fruit()
	check(t, fruit, Point{0, 0}, "nova fruta")
}

func TestBody(t *testing.T) {
	game := newGame()
	game.body, game.dir = []Point{{2, 2}, {3, 2}, {3, 3}, {2, 3}, {1, 3}}, Down
	fruitAt(game, 9, 7)
	check(t, game.Step(), Died, "bateu no corpo")

	game = newGame()
	game.body, game.dir = []Point{{2, 2}, {3, 2}, {3, 3}, {2, 3}}, Down
	fruitAt(game, 9, 7)
	check(t, game.Step(), Moved, "entrou na célula que a cauda deixou")
}

func TestFullBoardWins(t *testing.T) {
	game := New(Options{Width: 4, Height: 1, Rand: first})
	game.body = []Point{{2, 0}, {1, 0}, {0, 0}}
	fruitAt(game, 3, 0)
	check(t, game.Step(), Won, "comeu a última célula livre")
	check(t, game.Step(), Won, "vencida não anda")
	_, ok := game.Fruit()
	check(t, ok, false, "sem fruta no tabuleiro cheio")
}

func TestDefaultLevels(t *testing.T) {
	cases := []struct{ fruits, level, speed int }{
		{0, 1, 8}, {9, 1, 8}, {10, 2, 9}, {70, 8, 15}, {200, 21, 15},
	}
	game := newGame()
	for _, testCase := range cases {
		game.fruits = testCase.fruits
		check(t, game.Level(), testCase.level, "nível")
		check(t, game.Speed(), testCase.speed, "velocidade")
	}
}

// Cada fruta vale o nível em que foi comida.
func TestFruitValue(t *testing.T) {
	game := New(Options{Width: 200, Height: 1, Rand: first})
	game.body = []Point{{2, 0}, {1, 0}, {0, 0}}
	want := map[int]int{1: 1, 10: 10, 11: 12, 20: 30, 30: 60}
	for n := 1; n <= 30; n++ {
		fruitAt(game, game.Body()[0].X+1, 0)
		game.Step()
		if score, ok := want[n]; ok {
			check(t, game.Score(), score, "pontos")
		}
	}
	check(t, game.Level(), 4, "30 frutas: nível 4")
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
	for _, testCase := range cases {
		game := newGame(func(o *Options) { o.Speed, o.Levels = testCase.speed, testCase.levels })
		game.fruits = testCase.fruits
		check(t, game.Level(), testCase.level, testCase.name+": nível")
		check(t, game.Speed(), testCase.wantSpeed, testCase.name+": velocidade")
	}
}

func TestRandPicksTheCell(t *testing.T) {
	var asked []int
	game := newGame(func(o *Options) {
		o.Rand = func(n int) int { asked = append(asked, n); return n - 1 }
	})
	check(t, asked[0], 80-3, "sorteio recebe o número de células livres")
	fruit, _ := game.Fruit()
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
	for _, testCase := range cases {
		w, h, ok := BoardSize(testCase.board, testCase.rows, testCase.cols, testCase.aw)
		if w != testCase.w || h != testCase.h || ok != testCase.ok {
			t.Errorf("%s: %dx%d %v, esperava %dx%d %v", testCase.name, w, h, ok, testCase.w, testCase.h, testCase.ok)
		}
	}
}

func TestNeed(t *testing.T) {
	cols, rows := Need(39, 20)
	check(t, cols, 80, "colunas")
	check(t, rows, 24, "linhas")
}

func TestParseBoard(t *testing.T) {
	for _, tc := range []struct {
		board         string
		width, height int
		isFixed       bool
	}{
		{"auto", 0, 0, false},
		{"", 0, 0, false},
		{"12x20", 12, 20, true},
		{"999x999", 999, 999, true},
		{"12 x20", 0, 0, false},
	} {
		width, height, isFixed := parseBoard(tc.board)
		if width != tc.width || height != tc.height || isFixed != tc.isFixed {
			t.Errorf("parseBoard(%q) = %d, %d, %v", tc.board, width, height, isFixed)
		}
	}
	if width, height, _ := parseBoard(formatBoard(30, 18)); width != 30 || height != 18 {
		t.Errorf("formatBoard e parseBoard não se desfazem: %d, %d", width, height)
	}
}
