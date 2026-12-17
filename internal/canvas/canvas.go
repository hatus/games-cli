// Package canvas desenha na tela do tcell com a regra dos glifos largos:
// escrever sobre qualquer metade de um deles apaga o glifo inteiro, como o
// terminal faz. Sem ela o tcell esconde o que se escreve sobre a metade direita.
package canvas

import "github.com/gdamore/tcell/v3"

// Canvas é uma tela de células. Fora dela, nada é desenhado.
type Canvas struct {
	screen tcell.Screen
}

// New desenha em screen, que o chamador abre e fecha.
func New(screen tcell.Screen) Canvas {
	return Canvas{screen: screen}
}

// Size devolve as colunas e as linhas.
func (c Canvas) Size() (int, int) {
	return c.screen.Size()
}

// Clear apaga o quadro inteiro.
func (c Canvas) Clear() {
	c.screen.Clear()
}

// At devolve o glifo, o estilo e a largura da célula, como o tcell.Screen.
func (c Canvas) At(x, y int) (string, tcell.Style, int) {
	return c.screen.Get(x, y)
}

// Put escreve um glifo de uma coluna.
func (c Canvas) Put(x, y int, glyph string, style tcell.Style) {
	cols, rows := c.screen.Size()
	if x < 0 || y < 0 || x >= cols || y >= rows {
		return
	}
	if x > 0 {
		c.blankIfWide(x-1, y, x-1)
	}
	if x+1 < cols {
		c.blankIfWide(x, y, x+1)
	}
	c.screen.Put(x, y, glyph, style)
}

// Wide escreve um glifo de duas colunas (emoji). Sem a segunda coluna, vira
// espaço.
func (c Canvas) Wide(x, y int, glyph string, style tcell.Style) {
	if cols, _ := c.screen.Size(); x+1 >= cols {
		c.Put(x, y, " ", style)
		return
	}
	// a segunda coluna primeiro: apaga o que houver de outro glifo ali
	c.Put(x+1, y, " ", style)
	c.Put(x, y, " ", style)
	c.screen.Put(x, y, glyph, style)
}

// Text escreve um caractere por coluna, a partir de x.
func (c Canvas) Text(x, y int, text string, style tcell.Style) {
	for _, char := range text {
		c.Put(x, y, string(char), style)
		x++
	}
}

// blankIfWide troca por espaço a célula blank quando há um glifo largo em x: é a
// outra metade (ou o próprio glifo) que vai ficar órfã. O estilo dela se mantém.
func (c Canvas) blankIfWide(x, y, blank int) {
	if _, _, width := c.screen.Get(x, y); width != 2 {
		return
	}
	_, style, _ := c.screen.Get(blank, y)
	c.screen.Put(blank, y, " ", style)
}
