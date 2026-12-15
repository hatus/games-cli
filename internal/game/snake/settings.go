package snake

import (
	"maps"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/ui"
)

// Linhas do diálogo que não são chaves do snake.yaml: o board vira modo, largura
// e altura, porque texto livre não dá (w, a, s, d... são comandos).
const (
	boardWidthKey  = "board.width"
	boardHeightKey = "board.height"
	boardAuto      = "auto"
	boardFixed     = "fixo"
	maxBoardSide   = 999 // o que boardPattern aceita
	nextGameNote   = "Vale na próxima partida."
)

// settingRows são as linhas, na ordem do diálogo: só o que muda a experiência de
// quem joga. O ajuste fino (auto_width, levels) fica no snake.yaml. Tipo e limites
// das chaves do schema vêm de Schema(); aqui só o texto.
var settingRows = []ui.SettingRow{
	{Key: boardKey, Label: "Tabuleiro", Hint: "auto segue a janela.", Kind: ui.ChoiceKind, Options: []string{boardAuto, boardFixed}},
	{Key: boardWidthKey, Label: "Largura", Hint: "Largura do tabuleiro, em células.", Kind: ui.RangeKind, Min: MinWidth, Max: maxBoardSide},
	{Key: boardHeightKey, Label: "Altura", Hint: "Altura do tabuleiro, em células.", Kind: ui.RangeKind, Min: MinHeight, Max: maxBoardSide},
	{Key: wrapWallsKey, Label: "Atravessa parede", Short: "Atravessa", Hint: "Sai de um lado e volta do outro."},
	{Key: soundKey, Label: "Som", Hint: "Ao comer e ao perder; vale na hora."},
	{Key: speedStartKey, Label: "Velocidade inicial", Short: "Vel. ini", Hint: "Passos por segundo no começo."},
	{Key: speedMaxKey, Label: "Velocidade máxima", Short: "Vel. máx", Hint: "Teto de passos por segundo."},
}

// settingsDialog é o diálogo da cobrinha sobre o ui.Settings.
type settingsDialog struct {
	ui.Settings
	initial config.Values // a config que os valores mostrados representam
}

// newSettingsDialog abre o diálogo com cfg; width e height são o ponto de partida
// do tabuleiro fixo quando cfg está em auto.
func newSettingsDialog(cfg config.Values, width, height int) *settingsDialog {
	dialog := &settingsDialog{}
	dialog.Values = map[string]any{}
	for _, field := range Schema() {
		dialog.Values[field.Key] = cfg[field.Key]
	}
	mode := boardAuto
	if fixedWidth, fixedHeight, isFixed := parseBoard(cfg.Text(boardKey)); isFixed {
		mode = boardFixed
		width, height = fixedWidth, fixedHeight
	}
	dialog.Values[boardKey] = mode
	dialog.Values[boardWidthKey] = min(max(width, MinWidth), maxBoardSide)
	dialog.Values[boardHeightKey] = min(max(height, MinHeight), maxBoardSide)
	dialog.OnChange = dialog.changed
	dialog.showRows()
	dialog.initial = dialog.config()
	return dialog
}

// showRows monta as linhas do modo de tabuleiro atual.
func (d *settingsDialog) showRows() {
	fields := map[string]config.Field{}
	for _, field := range Schema() {
		fields[field.Key] = field
	}
	auto := d.Values[boardKey] == boardAuto
	d.Rows = d.Rows[:0]
	for _, row := range settingRows {
		isSideRow := row.Key == boardWidthKey || row.Key == boardHeightKey
		if auto && isSideRow {
			continue
		}
		if field, ok := fields[row.Key]; ok && row.Kind != ui.ChoiceKind {
			row.Min, row.Max = field.Min, field.Max
			row.Kind = ui.RangeKind
			if field.Kind == config.Bool {
				row.Kind = ui.ToggleKind
			}
		}
		d.Rows = append(d.Rows, row)
	}
}

// changed mantém mín ≤ máx, troca as linhas do tabuleiro e avisa quando a mudança
// só vale na próxima partida.
func (d *settingsDialog) changed(key string) {
	// a velocidade inicial não pode passar da máxima
	start, _ := d.Values[speedStartKey].(int)
	top, _ := d.Values[speedMaxKey].(int)
	if start > top {
		switch key {
		case speedStartKey:
			d.Values[speedMaxKey] = start
		case speedMaxKey:
			d.Values[speedStartKey] = top
		}
	}
	if key == boardKey {
		d.showRows()
	}
	d.Note = ""
	changes := d.changes()
	delete(changes, soundKey)
	if len(changes) > 0 {
		d.Note = nextGameNote
	}
}

// config é o que os valores mostrados gravariam.
func (d *settingsDialog) config() config.Values {
	out := config.Values{}
	for _, field := range Schema() {
		out[field.Key] = d.Values[field.Key]
	}
	if d.Values[boardKey] == boardFixed {
		width, _ := d.Values[boardWidthKey].(int) // sempre int: as linhas são de faixa
		height, _ := d.Values[boardHeightKey].(int)
		out[boardKey] = formatBoard(width, height)
	}
	return out
}

// changes são só as chaves que a pessoa mudou desde que o diálogo abriu.
func (d *settingsDialog) changes() config.Values {
	out := d.config()
	maps.DeleteFunc(out, func(key string, value any) bool { return d.initial[key] == value })
	return out
}
