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
func TypingBox(c canvas.Canvas, area Area, r TypingResult) {
	speed := []row{{text: fmt.Sprintf("%d ppm", r.WPM), style: Title}}
	if r.NewBest {
		speed = append(speed, row{text: "Novo recorde!", style: won})
	}
	accuracy := say(fmt.Sprintf("Precisão %d%%", r.Accuracy))
	raw := say(fmt.Sprintf("Bruto %d ppm", r.Raw))
	letters := []row{
		say(fmt.Sprintf("certas %d · erradas %d", r.Correct, r.Wrong)),
		say(fmt.Sprintf("a mais %d · faltou %d", r.Extra, r.Missed)),
		{text: r.Mode, style: Dim},
	}
	keys := []row{action("Tab/Enter", "De novo"), action("Ctrl+R", "Recordes"), action("Esc", "Voltar")}

	_, rows := c.Size()
	var d dialog
	for _, option := range [][][]row{
		{speed, append([]row{accuracy, raw}, letters...), keys},
		{speed, {accuracy, raw}, keys},
		{speed[:1], {accuracy}, keys},
		{{{text: fmt.Sprintf("%d ppm · %d%%", r.WPM, r.Accuracy), style: Title}}, keys},
	} {
		d = dialog{title: "Resultado", titleStyle: Title, sections: option}
		if d.shape(c, area).height() <= room(rows) {
			break
		}
	}
	d.draw(c, area)
}
