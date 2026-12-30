package ui

import (
	"fmt"

	"github.com/hatus/go-libs/tui"
	"github.com/hatus/go-libs/tui/canvas"
)

// TypingResult é o fim de um teste de digitação.
type TypingResult struct {
	WPM, Raw, Accuracy            int
	Correct, Wrong, Extra, Missed int
	Mode                          string // como "pt tempo 30s"
	NewBest                       bool
}

// TypingBox mostra o resultado do teste. Sem altura, saem primeiro as letras e o
// modo, depois o ppm bruto e o aviso de recorde, e por fim a precisão vai para a
// linha do ppm.
func TypingBox(canvas canvas.Canvas, area tui.Area, result TypingResult) {
	speed := []tui.Row{{Text: fmt.Sprintf("%d ppm", result.WPM), Style: tui.Title()}}
	if result.NewBest {
		speed = append(speed, tui.Row{Text: "Novo recorde!", Style: won})
	}
	accuracy := tui.Say(fmt.Sprintf("Precisão %d%%", result.Accuracy))
	raw := tui.Say(fmt.Sprintf("Bruto %d ppm", result.Raw))
	letters := []tui.Row{
		tui.Say(fmt.Sprintf("certas %d · erradas %d", result.Correct, result.Wrong)),
		tui.Say(fmt.Sprintf("a mais %d · faltou %d", result.Extra, result.Missed)),
		{Text: result.Mode, Style: tui.Dim()},
	}
	keys := []tui.Row{tui.Action("Tab/Enter", "De novo"), tui.Action("Ctrl+R", "Recordes"), tui.Action("Esc", "Voltar")}

	var options []tui.Dialog
	for _, sections := range [][][]tui.Row{
		{speed, append([]tui.Row{accuracy, raw}, letters...), keys},
		{speed, {accuracy, raw}, keys},
		{speed[:1], {accuracy}, keys},
		{{{Text: fmt.Sprintf("%d ppm · %d%%", result.WPM, result.Accuracy), Style: tui.Title()}}, keys},
	} {
		options = append(options, tui.Dialog{Title: "Resultado", TitleStyle: tui.Title(), Sections: sections})
	}
	tui.DrawFirstFit(canvas, area, options...)
}
