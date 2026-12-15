package snake

import (
	"regexp"

	"github.com/hatus/games-cli/internal/config"
)

// boardPattern aceita "auto" ou "LxA", até 999x999: o tabuleiro é criado
// (O(L×A)) antes de conferir se cabe na tela.
var boardPattern = regexp.MustCompile(`^(?:auto|\d{1,3}x\d{1,3})$`)

// Chaves de snake.yaml.
const (
	boardKey          = "board"
	autoWidthMinKey   = "auto_width.min"
	autoWidthMaxKey   = "auto_width.max"
	wrapWallsKey      = "wrap_walls"
	soundKey          = "sound"
	speedStartKey     = "speed.start"
	speedMaxKey       = "speed.max"
	levelFruitsKey    = "levels.fruits"
	levelSpeedStepKey = "levels.speed_step"
)

// Schema são as chaves de snake.yaml, além das comuns a todos os jogos.
func Schema() []config.Field {
	return []config.Field{
		{Key: boardKey, Kind: config.String, Default: "auto", Match: boardPattern},
		{Key: autoWidthMinKey, Kind: config.Int, Default: DefaultAutoWidth.Min, Min: 10, Max: 200},
		{Key: autoWidthMaxKey, Kind: config.Int, Default: DefaultAutoWidth.Max, Min: 10, Max: 200},
		{Key: wrapWallsKey, Kind: config.Bool, Default: false},
		{Key: soundKey, Kind: config.Bool, Default: true},
		{Key: speedStartKey, Kind: config.Int, Default: DefaultSpeed.Start, Min: 1, Max: 60},
		{Key: speedMaxKey, Kind: config.Int, Default: DefaultSpeed.Max, Min: 1, Max: 60},
		{Key: levelFruitsKey, Kind: config.Int, Default: DefaultLevels.Fruits, Min: 1, Max: 1000},
		{Key: levelSpeedStepKey, Kind: config.Int, Default: DefaultLevels.SpeedStep, Min: 0, Max: 60},
	}
}

// size é a tela que a cobrinha usa num terminal de termCols x termRows: a moldura e,
// se couber, o painel ao lado. Sem o painel, a largura toda (o terminal já é
// estreito). Um tabuleiro fixo maior que o terminal devolve o que ele precisa.
func size(cfg config.Values, termCols, termRows int) (cols, rows int) {
	width, height, ok := BoardSize(cfg.Text(boardKey), termRows, termCols, autoWidthFrom(cfg))
	if !ok {
		return termCols, termRows
	}
	needCols, needRows := Need(width, height)
	if panelFits(termCols, needCols) {
		return needCols + panelCols, needRows
	}
	return max(termCols, needCols), needRows
}

// optionsFrom monta as opções da partida com o tabuleiro já resolvido.
func optionsFrom(cfg config.Values, width, height int) Options {
	return Options{
		Width: width, Height: height,
		Wrap:   cfg.Bool(wrapWallsKey),
		Speed:  Speed{Start: cfg.Int(speedStartKey), Max: cfg.Int(speedMaxKey)},
		Levels: Levels{Fruits: cfg.Int(levelFruitsKey), SpeedStep: cfg.Int(levelSpeedStepKey)},
	}
}

func autoWidthFrom(cfg config.Values) AutoWidth {
	return AutoWidth{Min: cfg.Int(autoWidthMinKey), Max: cfg.Int(autoWidthMaxKey)}
}
