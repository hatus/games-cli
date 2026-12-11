package typer

import (
	_ "embed"
	"strings"
)

// As listas são próprias deste repositório: não copie as de outros programas, que
// têm licença própria.
var (
	//go:embed words/pt.txt
	ptWords string
	//go:embed words/en.txt
	enWords string
)

func wordList(language string) []string {
	if language == langEN {
		return strings.Fields(enWords)
	}
	return strings.Fields(ptWords)
}
