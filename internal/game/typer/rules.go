package typer

import (
	"slices"
	"time"
)

const (
	maxExtra = 10 // letras além do fim da palavra
	ahead    = 60 // no modo tempo, palavras prontas à frente do cursor
)

// word é uma palavra do texto e o que a pessoa digitou nela.
type word struct {
	target, typed []rune
}

func (w word) correct() bool { return slices.Equal(w.target, w.typed) }

// test é o texto de um teste e o que foi digitado. Não sabe do relógio: quem
// chama diz quanto tempo passou.
type test struct {
	words   []word
	current int
	list    []string
	rand    func(bound int) int
	limit   int // palavras do teste; 0 no modo tempo
	last    int // índice em list da última sorteada
	keys    int // teclas digitadas, apagadas inclusive
	hits    int // das quais certas
}

func newTest(list []string, limit int, rand func(bound int) int) *test {
	created := &test{list: list, rand: rand, limit: limit, last: -1}
	count := limit
	if count == 0 {
		count = ahead
	}
	for range count {
		created.add()
	}
	return created
}

// add sorteia uma palavra diferente da anterior.
func (t *test) add() {
	var i int
	if t.last < 0 || len(t.list) < 2 {
		i = t.rand(len(t.list))
	} else if i = t.rand(len(t.list) - 1); i >= t.last {
		i++
	}
	t.last = i
	t.words = append(t.words, word{target: []rune(t.list[i])})
}

// done diz se o texto acabou: só no modo palavras.
func (t *test) done() bool {
	if t.limit == 0 {
		return false
	}
	isLastWordRight := t.current == t.limit-1 && t.words[t.current].correct()
	return t.current >= t.limit || isLastWordRight
}

// typeRune digita um caractere; o espaço passa à palavra seguinte.
func (t *test) typeRune(letter rune) {
	if t.done() {
		return
	}
	word := &t.words[t.current]
	if letter == ' ' {
		t.space()
		return
	}
	if len(word.typed) >= len(word.target)+maxExtra {
		return
	}
	t.keys++
	if position := len(word.typed); position < len(word.target) && word.target[position] == letter {
		t.hits++
	}
	word.typed = append(word.typed, letter)
}

// space vai à próxima palavra. Sem nada digitado, é ignorado; antes do fim da
// palavra, conta como erro.
func (t *test) space() {
	word := t.words[t.current]
	if len(word.typed) == 0 {
		return
	}
	t.keys++
	if len(word.typed) >= len(word.target) {
		t.hits++
	}
	t.current++
	if t.limit == 0 {
		for len(t.words)-t.current < ahead {
			t.add()
		}
	}
}

// backspace apaga a última letra da palavra atual.
func (t *test) backspace() {
	if t.done() {
		return
	}
	if word := &t.words[t.current]; len(word.typed) > 0 {
		word.typed = word.typed[:len(word.typed)-1]
	}
}

// deleteWord apaga a palavra atual.
func (t *test) deleteWord() {
	if !t.done() {
		t.words[t.current].typed = nil
	}
}

// letters conta as letras certas, erradas, a mais e as que faltaram nas palavras
// já deixadas para trás.
func (t *test) letters() (correct, wrong, extra, missed int) {
	for i, word := range t.words[:min(t.current+1, len(t.words))] {
		for position, letter := range word.typed {
			switch {
			case position >= len(word.target):
				extra++
			case word.target[position] == letter:
				correct++
			default:
				wrong++
			}
		}
		if i < t.current {
			missed += max(len(word.target)-len(word.typed), 0)
		}
	}
	return correct, wrong, extra, missed
}

// wordCount conta as palavras certas e as erradas. A em andamento só entra
// quando já está certa.
func (t *test) wordCount() (correct, wrong int) {
	for i, word := range t.words[:min(t.current+1, len(t.words))] {
		switch {
		case word.correct():
			correct++
		case i < t.current:
			wrong++
		}
	}
	return correct, wrong
}

// stats são as palavras por minuto (de 5 letras), líquidas e brutas, e a
// precisão em porcentagem.
//
// Nas líquidas entram as palavras certas, com o espaço depois delas, e o começo
// certo da palavra em andamento. Nas brutas, tudo o que está digitado.
func (t *test) stats(elapsed time.Duration) (wpm, raw, accuracy int) {
	var net, all int
	for i, word := range t.words[:min(t.current+1, len(t.words))] {
		size := len(word.typed)
		if i < t.current {
			size++ // o espaço
		}
		all += size
		isPartial := i == t.current && len(word.typed) <= len(word.target) && slices.Equal(word.typed, word.target[:len(word.typed)])
		if word.correct() || isPartial {
			net += size
		}
	}
	if minutes := elapsed.Minutes(); minutes > 0 {
		wpm = int(float64(net)/5/minutes + 0.5)
		raw = int(float64(all)/5/minutes + 0.5)
	}
	if t.keys > 0 {
		accuracy = (t.hits*100 + t.keys/2) / t.keys
	}
	return wpm, raw, accuracy
}
