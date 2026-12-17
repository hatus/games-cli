package typer

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestWordLists(t *testing.T) {
	// com as letras a mais, a palavra ainda cabe na menor tela
	longest := needCols - 4 - maxExtra
	for _, language := range []string{langPT, langEN} {
		words, seen, accented := wordList(language), map[string]bool{}, false
		if len(words) < 200 {
			t.Errorf("%s: só %d palavras", language, len(words))
		}
		for _, w := range words {
			if w != strings.ToLower(w) || seen[w] || utf8.RuneCountInString(w) > longest {
				t.Errorf("%s: palavra inválida ou repetida %q", language, w)
			}
			seen[w] = true
			for _, letter := range w {
				if !unicode.IsLetter(letter) {
					t.Errorf("%s: %q tem o que não é letra", language, w)
				}
				accented = accented || letter > unicode.MaxASCII
			}
		}
		if accented != (language == langPT) {
			t.Errorf("%s: acentos = %v", language, accented)
		}
	}
}
