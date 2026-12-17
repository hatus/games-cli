package ui

import (
	"fmt"

	"github.com/hatus/games-cli/internal/canvas"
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
func TypingBox(canvas canvas.Canvas, area Area, result TypingResult) {
	speed := []row{{text: fmt.Sprintf("%d ppm", result.WPM), style: Title}}
	if result.NewBest {
		speed = append(speed, row{text: "Novo recorde!", style: won})
	}
	accuracy := say(fmt.Sprintf("Precisão %d%%", result.Accuracy))
	raw := say(fmt.Sprintf("Bruto %d ppm", result.Raw))
	letters := []row{
		say(fmt.Sprintf("certas %d · erradas %d", result.Correct, result.Wrong)),
		say(fmt.Sprintf("a mais %d · faltou %d", result.Extra, result.Missed)),
		{text: result.Mode, style: Dim},
	}
	keys := []row{action("Tab/Enter", "De novo"), action("Ctrl+R", "Recordes"), action("Esc", "Voltar")}

	_, rows := canvas.Size()
	var content dialog
	for _, option := range [][][]row{
		{speed, append([]row{accuracy, raw}, letters...), keys},
		{speed, {accuracy, raw}, keys},
		{speed[:1], {accuracy}, keys},
		{{{text: fmt.Sprintf("%d ppm · %d%%", result.WPM, result.Accuracy), style: Title}}, keys},
	} {
		content = dialog{title: "Resultado", titleStyle: Title, sections: option}
		if content.shape(canvas, area).height() <= room(rows) {
			break
		}
	}
	content.draw(canvas, area)
}
