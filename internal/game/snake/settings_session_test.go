package snake

import (
	"errors"
	"strings"
	"testing"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/input"
)

// saving liga um SaveConfig falso à partida e devolve o que ele recebeu.
func (f *fixture) saving(err error) *[]config.Values {
	var saved []config.Values
	f.session.save = func(changes config.Values) error {
		if err == nil {
			saved = append(saved, changes)
		}
		return err
	}
	return &saved
}

// edit abre o diálogo, mexe na linha key e salva.
func (f *fixture) edit(key string, kinds ...input.Kind) {
	f.t.Helper()
	f.send(input.Settings)
	press(f.t, f.session.dialog, key, kinds...)
	f.send(input.Enter)
}

func TestSettingsOpenAndCancel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		close input.Kind
	}{{"esc", input.Esc}, {"q", input.Quit}} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newFixture(t, options{})
			saved := fixture.saving(nil)
			fixture.send(input.Settings)
			check(t, fixture.state(), "paused:user", "o diálogo pausa")
			if !strings.Contains(fixture.screenText(), "Configurações") {
				t.Fatal("sem o diálogo")
			}
			quits := fixture.send(input.Down, input.Down, input.Right, tc.close)
			check(t, quits[len(quits)-1], false, "não sai do jogo")
			check(t, fixture.session.modal, noModal, "fechado")
			check(t, fixture.state(), "resuming", "volta como estava")
			check(t, len(*saved), 0, "nada gravado")
		})
	}
}

func TestSettingsKeepsUserPause(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.send(input.PauseToggle, input.Settings, input.Esc)
	check(t, fixture.state(), "paused:user", "a pausa de antes")
}

func TestSettingsApplyOnNextGame(t *testing.T) {
	fixture := newFixture(t, options{})
	saved := fixture.saving(nil)
	fixture.edit("wrap_walls", input.PauseToggle)
	check(t, len(*saved), 1, "gravou")
	check(t, (*saved)[0]["wrap_walls"], any(true), "valor gravado")
	fixture.scored(5)
	fixture.session.finish(Died)
	entry := fixture.saved()[0]
	check(t, strings.Contains(entry.Meta, `"wrap":0`), true, "meta da partida em curso: "+entry.Meta)
	fixture.send(input.Restart)
	check(t, fixture.session.cfg.Bool("wrap_walls"), true, "a próxima usa o novo")
}

func TestSettingsSoundAppliesNow(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.saving(nil)
	recorded := &recordedSound{}
	fixture.session.sound = recorded
	fixture.edit("sound", input.PauseToggle)
	check(t, recorded.isEnabled, true, "ligado na hora")
}

func TestSettingsSaveFailureKeepsDialog(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.saving(errors.New("disco cheio"))
	recorded := &recordedSound{}
	fixture.session.sound = recorded
	fixture.edit("sound", input.PauseToggle)
	check(t, fixture.session.modal, settingsModal, "segue aberto")
	check(t, len(fixture.warnings), 1, "aviso guardado")
	check(t, recorded.isEnabled, false, "nada aplicado")
	if text := fixture.screenText(); !strings.Contains(text, "Não salvou: disco cheio.") {
		t.Errorf("sem o erro:\n%s", text)
	}
}

func TestSettingsReadOnly(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.edit("sound", input.PauseToggle)
	check(t, fixture.session.modal, settingsModal, "segue aberto")
	if text := fixture.screenText(); !strings.Contains(text, readOnly) {
		t.Errorf("sem o aviso:\n%s", text)
	}
}

func TestSettingsOnGameOver(t *testing.T) {
	fixture := newFixture(t, options{})
	fixture.session.finish(Died)
	if !strings.Contains(fixture.screenText(), "c  Configurações") {
		t.Error("o fim de jogo mostra o atalho")
	}
	fixture.send(input.Settings)
	check(t, fixture.session.modal, settingsModal, "abre no fim de jogo")
	fixture.send(input.Esc, input.Restart)
	check(t, fixture.state(), "resuming", "recomeça")
}

// um tabuleiro fixo grande demais não pode prender no aviso de terminal pequeno
func TestSettingsEscapeFromOversizedBoard(t *testing.T) {
	fixture := newFixture(t, options{config: func(v config.Values) { v["board"] = "200x100" }})
	fixture.saving(nil)
	check(t, fixture.state(), "paused:small", "não cabe")
	if !strings.Contains(fixture.screenText(), "c config") {
		t.Error("o aviso mostra o atalho")
	}
	fixture.edit("board", input.Left)
	check(t, fixture.session.game.width < 200, true, "tabuleiro refeito")
	check(t, fixture.state(), "resuming", "volta a jogar")
}

func TestSettingsHiddenDialogOnlyCloses(t *testing.T) {
	fixture := newFixture(t, options{})
	saved := fixture.saving(nil)
	fixture.send(input.Settings)
	press(t, fixture.session.dialog, "sound", input.PauseToggle)
	fixture.send(resize{16, 6}, input.Enter)
	check(t, len(*saved), 0, "escondido não salva")
	fixture.send(input.Esc)
	check(t, fixture.session.modal, noModal, "fecha")
}

// no menor terminal, a caixa de fim de jogo fica dentro da moldura do tabuleiro
func TestGameOverWithConfigStaysInsideBoard(t *testing.T) {
	fixture := newFixture(t, options{cols: 22, rows: 12})
	fixture.session.finish(Died)
	text := fixture.screenText()
	lines := strings.Split(text, "\n")
	if !strings.Contains(text, "c  Configurações") || !strings.HasPrefix(lines[1], "╭────────────────────╮") {
		t.Errorf("moldura invadida ou sem o atalho:\n%s", text)
	}
}

// com folga na tela, os avisos não apagam as laterais do tabuleiro
func TestDialogsKeepBoardFrame(t *testing.T) {
	for name, open := range map[string]func(fixture *fixture){
		"pausa":    func(fixture *fixture) { fixture.send(input.PauseToggle) },
		"sair":     func(fixture *fixture) { fixture.scored(9); fixture.send(input.Quit) },
		"ajuda":    func(fixture *fixture) { fixture.send(input.Help) },
		"fim":      func(fixture *fixture) { fixture.session.finish(Died) },
		"contagem": func(*fixture) {},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newFixture(t, options{})
			open(fixture)
			// só o tabuleiro, para saber onde ele fica sem refazer a conta do drawGame
			area := drawGame(fixture.session.canvas, fixture.session.game, fixture.session.top)
			ox, edge := area.X-1, area.X+area.Width
			var top int
			for y := range 24 {
				if corner, _, _ := fixture.session.canvas.At(ox, y); corner == "╭" {
					top = y
				}
			}
			text := fixture.screenText() // agora o quadro inteiro
			for y := top + 1; y <= top+fixture.session.game.height; y++ {
				// célula a célula: o 🍎 ocupa duas colunas e desalinharia o texto
				left, _, _ := fixture.session.canvas.At(ox, y)
				right, _, _ := fixture.session.canvas.At(edge, y)
				if left != "│" || (right != "│" && right != "├" && right != "┤") {
					t.Fatalf("moldura apagada na linha %d (%q %q):\n%s", y, left, right, text)
				}
			}
		})
	}
}

// no menor terminal, o atalho do controle selecionado continua à vista
func TestSettingsShowsSpaceOnSmallestTerminal(t *testing.T) {
	fixture := newFixture(t, options{cols: 22, rows: 12})
	fixture.saving(nil)
	fixture.send(input.Settings, input.Down)
	if text := fixture.screenText(); !strings.Contains(text, "<space>/p marca") {
		t.Errorf("sem o atalho do checkbox:\n%s", text)
	}
}
