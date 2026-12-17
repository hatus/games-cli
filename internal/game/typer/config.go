package typer

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/hatus/games-cli/internal/config"
)

const gameName = "typer"

// Idiomas e modos que o typer.yaml aceita.
const (
	langPT    = "pt"
	langEN    = "en"
	modeTime  = "time"
	modeWords = "words"
)

var (
	languagePattern = regexp.MustCompile(`^(?:pt|en)$`)
	modePattern     = regexp.MustCompile(`^(?:time|words)$`)

	// os valores que as setas percorrem; o typer.yaml aceita outros
	timePresets  = []int{15, 30, 60}
	wordsPresets = []int{10, 25, 50}
)

// Chaves de typer.yaml.
const (
	languageKey = "language"
	modeKey     = "mode"
	timeKey     = "time"
	wordsKey    = "words"
	soundKey    = "sound"
)

// optionField é a opção que a tela inicial troca com as setas.
type optionField int

const (
	languageField optionField = iota
	modeField
	amountField  // o valor do modo: duração ou total de palavras
	optionFields // quantas são
)

// Schema são as chaves de typer.yaml, além das comuns a todos os jogos.
func Schema() []config.Field {
	return []config.Field{
		{Key: languageKey, Kind: config.String, Default: langPT, Match: languagePattern},
		{Key: modeKey, Kind: config.String, Default: modeTime, Match: modePattern},
		{Key: timeKey, Kind: config.Int, Default: 30, Min: 5, Max: 300},
		{Key: wordsKey, Kind: config.Int, Default: 25, Min: 5, Max: 500},
		{Key: soundKey, Kind: config.Bool, Default: true},
	}
}

// choice é o que a pessoa escolheu para o teste.
type choice struct {
	language, mode string
	seconds, words int
}

func choiceFrom(cfg config.Values) choice {
	return choice{
		language: cfg.Text(languageKey), mode: cfg.Text(modeKey),
		seconds: cfg.Int(timeKey), words: cfg.Int(wordsKey),
	}
}

// changes são as chaves em que c difere de cfg.
func (c choice) changes(cfg config.Values) config.Values {
	changes := config.Values{}
	for key, value := range map[string]any{
		languageKey: c.language, modeKey: c.mode, timeKey: c.seconds, wordsKey: c.words,
	} {
		if cfg[key] != value {
			changes[key] = value
		}
	}
	return changes
}

func (c choice) languageName() string {
	if c.language == langEN {
		return "inglês"
	}
	return "português"
}

func (c choice) modeName() string {
	if c.mode == modeWords {
		return "palavras"
	}
	return "tempo"
}

// amount é o valor do modo escolhido, como "30s" ou "25".
func (c choice) amount() string {
	if c.mode == modeWords {
		return fmt.Sprint(c.words)
	}
	return fmt.Sprintf("%ds", c.seconds)
}

// label identifica a combinação nos recordes (meta.mode): "pt tempo 30s". É
// gravado no banco: não segue os nomes da tela, que podem mudar.
func (c choice) label() string {
	if c.mode == modeWords {
		return fmt.Sprintf("%s palavras %d", c.language, c.words)
	}
	return fmt.Sprintf("%s tempo %ds", c.language, c.seconds)
}

// cycle troca o valor da opção option; step é +1 ou -1.
func (c choice) cycle(option optionField, step int) choice {
	switch {
	case option == languageField && c.language == langPT:
		c.language = langEN
	case option == languageField:
		c.language = langPT
	case option == modeField && c.mode == modeTime:
		c.mode = modeWords
	case option == modeField:
		c.mode = modeTime
	case c.mode == modeWords:
		c.words = nextPreset(wordsPresets, c.words, step)
	default:
		c.seconds = nextPreset(timePresets, c.seconds, step)
	}
	return c
}

// nextPreset é o preset seguinte a value no sentido de step, dando a volta.
func nextPreset(presets []int, value, step int) int {
	if step > 0 {
		if i := slices.IndexFunc(presets, func(preset int) bool { return preset > value }); i >= 0 {
			return presets[i]
		}
		return presets[0]
	}
	for _, preset := range slices.Backward(presets) {
		if preset < value {
			return preset
		}
	}
	return presets[len(presets)-1]
}
