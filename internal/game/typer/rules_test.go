package typer

import (
	"strings"
	"testing"
	"time"
)

func first(int) int { return 0 }

// text é um teste de palavras com o texto dado.
func text(words ...string) *test {
	t := &test{limit: len(words), list: words, rand: first}
	for _, w := range words {
		t.words = append(t.words, word{target: []rune(w)})
	}
	return t
}

func (t *test) write(s string) {
	for _, letter := range s {
		t.typeRune(letter)
	}
}

func check[T comparable](t *testing.T, got, want T, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, esperava %v", what, got, want)
	}
}

func letters(tt *test) [4]int {
	correct, wrong, extra, missed := tt.letters()
	return [4]int{correct, wrong, extra, missed}
}

func TestSpace(t *testing.T) {
	tt := text("casa", "rio", "sol")
	tt.write(" ")
	check(t, tt.current, 0, "espaço sem nada digitado")
	check(t, tt.keys, 0, "teclas")
	tt.write("ca ")
	check(t, tt.current, 1, "espaço no meio pula a palavra")
	check(t, letters(tt), [4]int{2, 0, 0, 2}, "o que faltou")
	check(t, tt.hits, 2, "o espaço antes da hora é erro")
}

func TestExtraLettersAreCapped(t *testing.T) {
	tt := text("a", "b")
	tt.write("a" + strings.Repeat("x", 20))
	check(t, letters(tt), [4]int{1, 0, maxExtra, 0}, "teto de letras a mais")
	check(t, tt.keys, 1+maxExtra, "o que passou do teto não conta")
}

func TestBackspaceStaysInTheWord(t *testing.T) {
	tt := text("ação", "rio")
	tt.write("açx")
	tt.backspace()
	tt.write("ão")
	check(t, tt.words[0].correct(), true, "corrigida, com acento")
	check(t, tt.keys, 5, "a apagada conta")
	check(t, tt.hits, 4, "só ela é erro")
	tt.write(" ")
	tt.backspace()
	check(t, tt.current, 1, "não volta à palavra anterior")
	check(t, len(tt.words[0].typed), 4, "nem a apaga")
	tt.write("ri")
	tt.deleteWord()
	check(t, len(tt.words[1].typed), 0, "Ctrl+W apaga a palavra")
}

func TestStats(t *testing.T) {
	tt := text("casa", "rio", "sol")
	// certa (4 letras + espaço), errada (3 + espaço) e o começo certo da terceira
	tt.write("casa rua so")
	wpm, raw, accuracy := tt.stats(12 * time.Second)
	check(t, wpm, 7, "líquidas: 7 letras em 0,2 min")
	check(t, raw, 11, "brutas: 11 letras em 0,2 min")
	check(t, accuracy, 82, "9 de 11 teclas")
	wpm, raw, _ = tt.stats(0)
	check(t, wpm+raw, 0, "sem tempo não há velocidade")
}

func TestWordsModeEnds(t *testing.T) {
	tt := text("casa", "rio")
	tt.write("casa ri")
	check(t, tt.done(), false, "falta uma letra")
	tt.write("o")
	check(t, tt.done(), true, "a última certa encerra")
	tt.write("x")
	check(t, len(tt.words[1].typed), 3, "depois do fim nada entra")

	tt = text("casa", "rio")
	tt.write("casa rua")
	check(t, tt.done(), false, "última errada: dá para corrigir")
	tt.write(" ")
	check(t, tt.done(), true, "ou o espaço encerra")
	tt.backspace()
	tt.write(" y")
	check(t, tt.current, 2, "parado no fim")
}

func TestNewTest(t *testing.T) {
	tt := newTest([]string{"a", "b", "c"}, 0, first)
	check(t, len(tt.words), ahead, "modo tempo já com palavras à frente")
	for i := 1; i < len(tt.words); i++ {
		if string(tt.words[i].target) == string(tt.words[i-1].target) {
			t.Fatalf("palavra %d repetida", i)
		}
	}
	tt.write(string(tt.words[0].target) + " ")
	check(t, len(tt.words)-tt.current, ahead, "gera mais conforme avança")
	check(t, tt.done(), false, "no modo tempo o texto não acaba")
	check(t, len(newTest([]string{"a"}, 10, first).words), 10, "modo palavras")
}

func TestWordCount(t *testing.T) {
	tt := text("casa", "rio", "sol", "mar")
	tt.write("casa rua so")
	correct, wrong := tt.wordCount()
	check(t, [2]int{correct, wrong}, [2]int{1, 1}, "a palavra pela metade não conta")
	tt.write("l")
	correct, _ = tt.wordCount()
	check(t, correct, 2, "já certa, conta")
}
