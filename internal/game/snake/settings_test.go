package snake

import (
	"strings"
	"testing"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/input"
)

func defaults() config.Values {
	cfg, _ := config.Load("", gameName, Schema())
	return cfg
}

// press leva o cursor até a linha de key e aplica os eventos.
func press(t *testing.T, d *settingsDialog, key string, kinds ...input.Kind) {
	t.Helper()
	for range d.Rows {
		if d.Selected().Key == key {
			for _, k := range kinds {
				d.Key(input.Event{Kind: k})
			}
			return
		}
		d.Key(input.Event{Kind: input.Down})
	}
	t.Fatalf("sem a linha %s", key)
}

// o menu tem só o essencial; o resto fica no snake.yaml
func TestSettingsRows(t *testing.T) {
	for board, want := range map[string]string{
		"auto":  "board wrap_walls sound speed.start speed.max",
		"30x20": "board board.width board.height wrap_walls sound speed.start speed.max",
	} {
		cfg := defaults()
		cfg["board"] = board
		var keys []string
		for _, row := range newSettingsDialog(cfg, 10, 8).Rows {
			keys = append(keys, row.Key)
		}
		check(t, strings.Join(keys, " "), want, board)
	}
}

func TestSettingsBoard(t *testing.T) {
	d := newSettingsDialog(defaults(), 12, 22)
	if len(d.changes()) != 0 {
		t.Fatalf("abrir não muda nada: %v", d.changes())
	}
	press(t, d, "board", input.Right)
	check(t, d.changes()["board"], any("12x22"), "auto para fixo")
	press(t, d, boardWidthKey, input.PageUp)
	check(t, d.changes()["board"], any("22x22"), "largura")
	check(t, d.Note, nextGameNote, "aviso")
	press(t, d, "board", input.Left)
	check(t, len(d.changes()), 0, "volta ao auto")
	check(t, d.Note, "", "sem aviso")

	cfg := defaults()
	cfg["board"] = "30x20"
	d = newSettingsDialog(cfg, 0, 0)
	check(t, len(d.changes()), 0, "fixo salvo")
	press(t, d, "board", input.Right)
	check(t, d.changes()["board"], any("auto"), "fixo para auto")
}

// um board fixo abaixo do mínimo é mostrado no mínimo, mas não é regravado
func TestSettingsUntouchedBoardIsNotRewritten(t *testing.T) {
	cfg := defaults()
	cfg["board"] = "5x5"
	d := newSettingsDialog(cfg, 0, 0)
	press(t, d, "sound", input.PauseToggle)
	check(t, len(d.changes()), 1, "só o som")
	check(t, d.Note, "", "o som vale na hora")
}

func TestSettingsCrossLimits(t *testing.T) {
	d := newSettingsDialog(defaults(), 10, 8)
	press(t, d, "speed.start", input.End)
	check(t, d.changes()["speed.max"], any(60), "mínimo arrasta o máximo")
	press(t, d, "speed.max", input.Home)
	check(t, d.Values["speed.start"], any(1), "máximo arrasta o mínimo")
}

func TestSettingsLabelsFitSmallestTerminal(t *testing.T) {
	fixture := newFixture(t, options{cols: 22, rows: 12})
	fixture.send(input.Settings)
	for range fixture.session.dialog.Rows {
		if text := fixture.screenText(); strings.Contains(text, "▸") == false {
			t.Fatalf("cursor fora da vista:\n%s", text)
		} else if line := selectedLine(text); strings.Contains(line, "…") {
			t.Errorf("rótulo cortado: %q", line)
		}
		fixture.send(input.Down)
	}
}

func selectedLine(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, "▸ ") {
			return line
		}
	}
	return ""
}
