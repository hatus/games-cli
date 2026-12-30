// Package ui são as telas dos jogos: pausa, contagem, ajuda, confirmação de
// saída, game over e resultado da digitação. As caixas vêm de go-libs/tui.
//
// Todo texto é de uma coluna por caractere (sem emoji nem CJK).
package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/hatus/go-libs/tui"
	"github.com/hatus/go-libs/tui/canvas"
)

// Estilos do fim de partida.
var (
	won  = tcell.StyleDefault.Foreground(tcell.PaletteColor(114)).Bold(true)
	lost = tcell.StyleDefault.Foreground(tcell.PaletteColor(167)).Bold(true)
)

// PauseBox é a caixa de pausa; na pausa por foco o p também retoma.
func PauseBox(canvas canvas.Canvas, area tui.Area, byFocus bool) {
	title := "Pausa"
	var info []tui.Row
	if byFocus {
		title, info = "Sem foco", []tui.Row{tui.Say("Volte ao terminal para continuar.")}
	}
	tui.Dialog{Title: title, TitleStyle: tui.Title(), Sections: [][]tui.Row{
		info, {
			tui.Action("p/<space>", "Voltar"),
			{Key: "c", Text: "Configurações", Short: "Config", Style: tcell.StyleDefault},
			tui.Action("?", "Atalhos"),
			tui.Action("q", "Sair"),
		},
	}}.Draw(canvas, area)
}

// CountdownBox é a contagem antes do início ou da retomada.
func CountdownBox(canvas canvas.Canvas, area tui.Area, seconds int, starting bool) {
	label := "Retoma em"
	if starting {
		label = "Começa em"
	}
	tui.Dialog{Sections: [][]tui.Row{{tui.Say(fmt.Sprintf("%s %d", label, seconds))}}}.Draw(canvas, area)
}

// HelpBox mostra os atalhos em duas colunas. No menor terminal (22x12) toma a
// tela toda, menos a última linha, e o rodapé continua à vista.
func HelpBox(canvas canvas.Canvas, area tui.Area) {
	tui.Dialog{Title: "Atalhos", TitleStyle: tui.Title(), Sections: [][]tui.Row{{
		tui.Action("↑↓←→", "mover"), tui.Action("wasd", "mover"), tui.Action("hjkl", "mover"),
		tui.Action("p/<space>", "pausa"), tui.Action("P", "só pausa"), tui.Action("c", "config"),
		tui.Action("q", "sair"), tui.Action("Ctrl+C", "sai já"), tui.Action("?/Esc", "fecha"),
	}}}.Draw(canvas, area)
}

// QuitBox confirma a saída no meio da partida. Sem pontos, não os mostra; canSave
// diz que eles vão para os recordes.
func QuitBox(canvas canvas.Canvas, area tui.Area, score int, canSave bool) {
	var info []tui.Row
	switch {
	case score == 0:
	case !canSave:
		info = []tui.Row{tui.Say(fmt.Sprintf("Pontos %d", score))}
	case score == 1:
		info = []tui.Row{tui.Say("1 ponto será salvo.")}
	default:
		info = []tui.Row{tui.Say(fmt.Sprintf("%d pontos serão salvos.", score))}
	}
	tui.Dialog{Title: "Sair?", TitleStyle: tui.Title(), Sections: [][]tui.Row{
		info, {tui.Action("Enter", "Sair"), tui.Action("Esc", "Voltar"), tui.Action("p/<space>", "Voltar")},
	}}.Draw(canvas, area)
}

// Result é o fim de uma partida.
type Result struct {
	Score   int
	Won     bool
	NewBest bool
	Config  bool // o jogo tem configurações: mostra o atalho c se sobrar altura
}

// GameOver mostra o resultado sobre o jogo. Com altura, o GAME OVER vai grande;
// sem ela vira o título, e depois saem o recorde, o atalho das configurações e os
// pontos.
func GameOver(canvas canvas.Canvas, area tui.Area, result Result) {
	_, rows := canvas.Size()
	if rows < 4 || area.Cols(canvas) < 4 {
		canvas.Text(0, 0, "r q", tui.Dim())
		return
	}
	if !result.Won {
		big := bigGameOver(result)
		if area.Cols(canvas) >= 17 && big.Fits(canvas, area) {
			big.Draw(canvas, area)
			return
		}
	}
	tui.DrawFirstFit(canvas, area, compactGameOver(result)...)
}

// summary são os pontos e, se houver, o aviso de recorde.
func (r Result) summary() []tui.Row {
	rows := []tui.Row{tui.Say(fmt.Sprintf("Pontos %d", r.Score))}
	if r.NewBest {
		rows = append(rows, tui.Row{Text: "Novo recorde!", Style: tui.Title()})
	}
	return rows
}

// keys são os atalhos do fim de jogo.
func (r Result) keys() []tui.Row {
	again, quit := tui.Action("r", "Recomeçar"), tui.Action("q", "Sair")
	if r.Config {
		return []tui.Row{again, tui.Action("c", "Configurações"), quit}
	}
	return []tui.Row{again, quit}
}

// bigGameOver é o fim de jogo com o GAME OVER grande, sem título.
func bigGameOver(result Result) tui.Dialog {
	banner := []tui.Row{{Text: "G A M E", Style: lost}, {Text: "O V E R", Style: lost}}
	return tui.Dialog{Sections: [][]tui.Row{banner, result.summary(), result.keys()}}
}

// compactGameOver são os fins de jogo com título, do mais completo ao menor.
func compactGameOver(result Result) []tui.Dialog {
	title, style := "Game over", lost
	if result.Won {
		title, style = "Vitória", won
	}
	full, points := result.summary(), result.summary()[:1]
	short := []tui.Row{tui.Action("r", "Recomeçar"), tui.Action("q", "Sair")}
	var options []tui.Dialog
	for _, sections := range [][][]tui.Row{{full, result.keys()}, {points, result.keys()}, {points, short}, {nil, short}} {
		options = append(options, tui.Dialog{Title: title, TitleStyle: style, Sections: sections})
	}
	return options
}
