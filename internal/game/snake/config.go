package snake

import (
	"regexp"

	"github.com/hatus/games-cli/internal/config"
)

// boardPattern aceita "auto" ou "LxA", até 999x999: o tabuleiro é criado
// (O(L×A)) antes de conferir se cabe na tela.
var boardPattern = regexp.MustCompile(`^(?:auto|\d{1,3}x\d{1,3})$`)

// Schema são as chaves de snake.yaml, além das comuns a todos os jogos.
func Schema() []config.Field {
	return []config.Field{
		{Key: "board", Kind: config.String, Default: "auto", Match: boardPattern},
		{Key: "auto_width.min", Kind: config.Int, Default: DefaultAutoWidth.Min, Min: 10, Max: 200},
		{Key: "auto_width.max", Kind: config.Int, Default: DefaultAutoWidth.Max, Min: 10, Max: 200},
		{Key: "wrap_walls", Kind: config.Bool, Default: false},
		{Key: "sound", Kind: config.Bool, Default: true},
		{Key: "speed.start", Kind: config.Int, Default: DefaultSpeed.Start, Min: 1, Max: 60},
		{Key: "speed.max", Kind: config.Int, Default: DefaultSpeed.Max, Min: 1, Max: 60},
		{Key: "levels.fruits", Kind: config.Int, Default: DefaultLevels.Fruits, Min: 1, Max: 1000},
		{Key: "levels.speed_step", Kind: config.Int, Default: DefaultLevels.SpeedStep, Min: 0, Max: 60},
	}
}

// optionsFrom monta as opções da partida com o tabuleiro já resolvido.
func optionsFrom(cfg config.Values, width, height int) Options {
	return Options{
		Width: width, Height: height,
		Wrap:   cfg.Bool("wrap_walls"),
		Speed:  Speed{Start: cfg.Int("speed.start"), Max: cfg.Int("speed.max")},
		Levels: Levels{Fruits: cfg.Int("levels.fruits"), SpeedStep: cfg.Int("levels.speed_step")},
	}
}

func autoWidthFrom(cfg config.Values) AutoWidth {
	return AutoWidth{Min: cfg.Int("auto_width.min"), Max: cfg.Int("auto_width.max")}
}
