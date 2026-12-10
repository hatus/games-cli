package snake

import (
	"fmt"
	"maps"
	"strconv"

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
	{Key: "board", Label: "Tabuleiro", Hint: "auto segue a janela.", Kind: ui.ChoiceKind, Options: []string{boardAuto, boardFixed}},
	{Key: boardWidthKey, Label: "Largura", Hint: "Largura do tabuleiro, em células.", Kind: ui.RangeKind, Min: MinWidth, Max: maxBoardSide},
	{Key: boardHeightKey, Label: "Altura", Hint: "Altura do tabuleiro, em células.", Kind: ui.RangeKind, Min: MinHeight, Max: maxBoardSide},
	{Key: "wrap_walls", Label: "Atravessa parede", Short: "Atravessa", Hint: "Sai de um lado e volta do outro."},
	{Key: "sound", Label: "Som", Hint: "Ao comer e ao perder; vale na hora."},
	{Key: "speed.start", Label: "Velocidade inicial", Short: "Vel. ini", Hint: "Passos por segundo no começo."},
	{Key: "speed.max", Label: "Velocidade máxima", Short: "Vel. máx", Hint: "Teto de passos por segundo."},
}

// a velocidade inicial não pode passar da máxima
const (
	speedStartKey = "speed.start"
	speedMaxKey   = "speed.max"
)

// settingsDialog é o diálogo da cobrinha sobre o ui.Settings.
type settingsDialog struct {
	ui.Settings
	initial config.Values // a config que os valores mostrados representam
}

// newSettingsDialog abre o diálogo com cfg; width e height são o ponto de partida
// do tabuleiro fixo quando cfg está em auto.
func newSettingsDialog(cfg config.Values, width, height int) *settingsDialog {
	d := &settingsDialog{}
	d.Values = map[string]any{}
	for _, f := range Schema() {
		d.Values[f.Key] = cfg[f.Key]
	}
	mode := boardAuto
	if m := fixedBoard.FindStringSubmatch(cfg.Text("board")); m != nil {
		mode = boardFixed
		width, _ = strconv.Atoi(m[1]) // até 3 dígitos, pelo boardPattern
		height, _ = strconv.Atoi(m[2])
	}
	d.Values["board"] = mode
	d.Values[boardWidthKey] = min(max(width, MinWidth), maxBoardSide)
	d.Values[boardHeightKey] = min(max(height, MinHeight), maxBoardSide)
	d.OnChange = d.changed
	d.showRows()
	d.initial = d.config()
	return d
}

// showRows monta as linhas do modo de tabuleiro atual.
func (d *settingsDialog) showRows() {
	fields := map[string]config.Field{}
	for _, f := range Schema() {
		fields[f.Key] = f
	}
	auto := d.Values["board"] == boardAuto
	d.Rows = d.Rows[:0]
	for _, row := range settingRows {
		if auto && (row.Key == boardWidthKey || row.Key == boardHeightKey) {
			continue
		}
		if f, ok := fields[row.Key]; ok && row.Kind != ui.ChoiceKind {
			row.Min, row.Max = f.Min, f.Max
			row.Kind = ui.RangeKind
			if f.Kind == config.Bool {
				row.Kind = ui.ToggleKind
			}
		}
		d.Rows = append(d.Rows, row)
	}
}

// changed mantém mín ≤ máx, troca as linhas do tabuleiro e avisa quando a mudança
// só vale na próxima partida.
func (d *settingsDialog) changed(key string) {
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
	if key == "board" {
		d.showRows()
	}
	d.Note = ""
	changes := d.changes()
	delete(changes, "sound")
	if len(changes) > 0 {
		d.Note = nextGameNote
	}
}

// config é o que os valores mostrados gravariam.
func (d *settingsDialog) config() config.Values {
	out := config.Values{}
	for _, f := range Schema() {
		out[f.Key] = d.Values[f.Key]
	}
	if d.Values["board"] == boardFixed {
		out["board"] = fmt.Sprintf("%dx%d", d.Values[boardWidthKey], d.Values[boardHeightKey])
	}
	return out
}

// changes são só as chaves que a pessoa mudou desde que o diálogo abriu.
func (d *settingsDialog) changes() config.Values {
	out := d.config()
	maps.DeleteFunc(out, func(key string, value any) bool { return d.initial[key] == value })
	return out
}
