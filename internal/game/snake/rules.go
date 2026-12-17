// Package snake é a cobrinha clássica: come frutas e a cauda cresce.
//
// Este arquivo tem só as regras, sem terminal e com o sorteio injetável.
// Inverter a direção sobre o próprio corpo é ignorado; até 2 viradas ficam na
// fila por passo (dá para fazer um "U" rápido). Bater na parede mata, ou
// atravessa com Wrap. Bater no corpo mata — exceto na ponta da cauda, que sai do
// lugar no mesmo passo. A fruta cai numa célula livre aleatória; tabuleiro cheio
// é vitória.
//
// Níveis: a cada Levels.Fruits frutas a cobrinha sobe de nível; cada nível anda
// Levels.SpeedStep passos por segundo a mais (até Speed.Max) e cada fruta vale o
// nível em que foi comida. No teto da velocidade o nível continua subindo.
package snake

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
)

// Point é uma célula do tabuleiro; a origem é o canto superior esquerdo.
type Point struct{ X, Y int }

// Direction é para onde a cobrinha anda.
type Direction int

// Direções possíveis.
const (
	Up Direction = iota
	Down
	Left
	Right
)

func (d Direction) delta() Point {
	return [...]Point{Up: {0, -1}, Down: {0, 1}, Left: {-1, 0}, Right: {1, 0}}[d]
}

func (d Direction) opposite() Direction {
	return [...]Direction{Up: Down, Down: Up, Left: Right, Right: Left}[d]
}

// Result é o que aconteceu num passo.
type Result int

// Resultados de um passo. Died e Won encerram a partida.
const (
	Moved Result = iota
	Ate
	Died
	Won
)

// Speed é a velocidade em passos por segundo.
type Speed struct{ Start, Max int }

// Levels diz quando se sobe de nível e quanto a velocidade aumenta.
type Levels struct{ Fruits, SpeedStep int }

// AutoWidth são os limites da largura do tabuleiro automático, em células.
type AutoWidth struct{ Min, Max int }

// Padrões da config.
var (
	DefaultSpeed     = Speed{Start: 8, Max: 15}
	DefaultLevels    = Levels{Fruits: 10, SpeedStep: 1}
	DefaultAutoWidth = AutoWidth{Min: 10, Max: 20}
)

// Menor tabuleiro jogável, em células.
const (
	MinWidth  = 10
	MinHeight = 8
)

const (
	initialLength = 3
	maxQueued     = 2
)

// Medidas da tela em volta do tabuleiro.
const (
	cellCols   = 2 // colunas por célula, para o tabuleiro ficar quadrado
	frameCols  = 2 // as duas laterais da moldura
	chromeRows = 4 // topo e base da moldura, cabeçalho e rodapé
)

// Options configura uma partida. Speed, Levels e Rand zerados usam os padrões.
type Options struct {
	Width, Height int
	Wrap          bool
	Speed         Speed
	Levels        Levels
	// Rand devolve um número em [0, bound).
	Rand func(bound int) int
}

// Game é o estado de uma partida.
type Game struct {
	width, height int
	canWrap       bool
	speed         Speed
	levels        Levels
	rand          func(bound int) int

	body     []Point // a cabeça é o primeiro
	dir      Direction
	queue    []Direction
	fruit    Point
	hasFruit bool
	score    int
	fruits   int
	outcome  Result // Moved enquanto a partida está em curso
}

// New começa uma partida: 3 células no meio, andando para a direita.
func New(opts Options) *Game {
	game := &Game{
		width: opts.Width, height: opts.Height, canWrap: opts.Wrap,
		speed: opts.Speed, levels: opts.Levels, rand: opts.Rand, dir: Right,
	}
	if game.speed == (Speed{}) {
		game.speed = DefaultSpeed
	}
	if game.levels == (Levels{}) {
		game.levels = DefaultLevels
	}
	if game.rand == nil {
		game.rand = rand.IntN
	}
	for i := range initialLength {
		game.body = append(game.body, Point{game.width/2 - i, game.height / 2})
	}
	game.placeFruit()
	return game
}

// Width é a largura do tabuleiro em células.
func (g *Game) Width() int { return g.width }

// Height é a altura do tabuleiro em células.
func (g *Game) Height() int { return g.height }

// Body são as células da cobrinha, da cabeça à cauda. Não altere.
func (g *Game) Body() []Point { return g.body }

// Fruit devolve a posição da fruta; false se o tabuleiro está cheio.
func (g *Game) Fruit() (Point, bool) { return g.fruit, g.hasFruit }

// Score são os pontos da partida.
func (g *Game) Score() int { return g.score }

// Fruits é quantas frutas foram comidas.
func (g *Game) Fruits() int { return g.fruits }

// Direction é a direção do último passo.
func (g *Game) Direction() Direction { return g.dir }

// Level começa em 1 e sobe a cada Levels.Fruits frutas, sem teto.
func (g *Game) Level() int { return 1 + g.fruits/max(g.levels.Fruits, 1) }

// FruitsInLevel são as frutas comidas no nível atual: 0 logo que ele muda.
func (g *Game) FruitsInLevel() int { return g.fruits % max(g.levels.Fruits, 1) }

// Speed são os passos por segundo agora. Max abaixo de Start fica no Start.
func (g *Game) Speed() int {
	speed := g.speed.Start + (g.Level()-1)*g.levels.SpeedStep
	return min(speed, max(g.speed.Start, g.speed.Max))
}

// Turn enfileira uma virada.
func (g *Game) Turn(direction Direction) {
	last := g.dir
	if queued := len(g.queue); queued > 0 {
		last = g.queue[queued-1]
	}
	if direction == last || direction == last.opposite() || len(g.queue) >= maxQueued {
		return
	}
	g.queue = append(g.queue, direction)
}

// Step anda um passo. Com a partida encerrada, repete o resultado final.
func (g *Game) Step() Result {
	if g.outcome != Moved {
		return g.outcome
	}
	if len(g.queue) > 0 {
		g.dir, g.queue = g.queue[0], g.queue[1:]
	}
	offset := g.dir.delta()
	next := Point{g.body[0].X + offset.X, g.body[0].Y + offset.Y}
	isOutside := next.X < 0 || next.Y < 0 || next.X >= g.width || next.Y >= g.height
	if isOutside {
		if !g.canWrap {
			g.outcome = Died
			return Died
		}
		// o % do Go mantém o sinal: soma o tamanho antes
		next = Point{(next.X + g.width) % g.width, (next.Y + g.height) % g.height}
	}
	isEating := g.hasFruit && next == g.fruit
	// a ponta da cauda sai do lugar neste passo, a não ser que a cobrinha cresça
	solid := g.body
	if !isEating {
		solid = g.body[:len(g.body)-1]
	}
	if slices.Contains(solid, next) {
		g.outcome = Died
		return Died
	}
	g.body = append([]Point{next}, solid...)
	if !isEating {
		return Moved
	}
	g.score += g.Level() // antes de contar a fruta: vale o nível de antes dela
	g.fruits++
	if !g.placeFruit() {
		g.outcome = Won
		return Won
	}
	return Ate
}

// placeFruit sorteia uma célula livre; false se não há nenhuma.
func (g *Game) placeFruit() bool {
	busy := make(map[Point]bool, len(g.body))
	for _, point := range g.body {
		busy[point] = true
	}
	var free []Point
	for y := range g.height {
		for x := range g.width {
			if point := (Point{x, y}); !busy[point] {
				free = append(free, point)
			}
		}
	}
	g.hasFruit = len(free) > 0
	if g.hasFruit {
		g.fruit = free[g.rand(len(free))]
	}
	return g.hasFruit
}

// Need são as colunas e linhas que o tabuleiro precisa: 2 colunas por célula
// mais a moldura; a altura mais a moldura, o cabeçalho e o rodapé.
func Need(width, height int) (cols, rows int) { return cellCols*width + frameCols, height + chromeRows }

var fixedBoard = regexp.MustCompile(`^(\d+)x(\d+)$`)

// parseBoard lê um tabuleiro fixo "LxA"; isFixed é false para qualquer outro
// valor, o automático. Lado que não cabe num int vale 0.
func parseBoard(board string) (width, height int, isFixed bool) {
	match := fixedBoard.FindStringSubmatch(board)
	if match == nil {
		return 0, 0, false
	}
	width, _ = strconv.Atoi(match[1])
	height, _ = strconv.Atoi(match[2])
	return width, height, true
}

// formatBoard escreve um tabuleiro fixo como parseBoard o lê.
func formatBoard(width, height int) string { return fmt.Sprintf("%dx%d", width, height) }

// BoardSize resolve o tamanho do tabuleiro para uma janela de rows x cols.
// "LxA" é fixo (nunca abaixo do mínimo). Qualquer outro valor é automático:
// altura = toda a janela; largura = metade da altura (retrato, como um celular),
// presa entre autoWidth.Min e autoWidth.Max (Max abaixo de Min vale Min) e ao que cabe.
// ok é false se não dá nem o mínimo.
func BoardSize(board string, rows, cols int, autoWidth AutoWidth) (width, height int, ok bool) {
	if fixedWidth, fixedHeight, isFixed := parseBoard(board); isFixed {
		return max(fixedWidth, MinWidth), max(fixedHeight, MinHeight), true
	}
	height = rows - chromeRows
	minWidth := max(autoWidth.Min, MinWidth)
	maxWidth := max(autoWidth.Max, minWidth)
	width = min(max((height+1)/2, minWidth), maxWidth)
	width = min(width, (cols-frameCols)/cellCols)
	if width < minWidth || height < MinHeight {
		return 0, 0, false
	}
	return width, height, true
}
