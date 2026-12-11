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
	rand    func(n int) int
	limit   int // palavras do teste; 0 no modo tempo
	last    int // índice em list da última sorteada
	keys    int // teclas digitadas, apagadas inclusive
	hits    int // das quais certas
}

func newTest(list []string, limit int, rand func(n int) int) *test {
	t := &test{list: list, rand: rand, limit: limit, last: -1}
	n := limit
	if n == 0 {
		n = ahead
	}
	for range n {
		t.add()
	}
	return t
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
	return t.current >= t.limit || t.current == t.limit-1 && t.words[t.current].correct()
}

// typeRune digita um caractere; o espaço passa à palavra seguinte.
func (t *test) typeRune(r rune) {
	if t.done() {
		return
	}
	w := &t.words[t.current]
	if r == ' ' {
		t.space()
		return
	}
	if len(w.typed) >= len(w.target)+maxExtra {
		return
	}
	t.keys++
	if n := len(w.typed); n < len(w.target) && w.target[n] == r {
		t.hits++
	}
	w.typed = append(w.typed, r)
}

// space vai à próxima palavra. Sem nada digitado, é ignorado; antes do fim da
// palavra, conta como erro.
func (t *test) space() {
	w := t.words[t.current]
	if len(w.typed) == 0 {
		return
	}
	t.keys++
	if len(w.typed) >= len(w.target) {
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
	if w := &t.words[t.current]; len(w.typed) > 0 {
		w.typed = w.typed[:len(w.typed)-1]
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
	for i, w := range t.words[:min(t.current+1, len(t.words))] {
		for n, r := range w.typed {
			switch {
			case n >= len(w.target):
				extra++
			case w.target[n] == r:
				correct++
			default:
				wrong++
			}
		}
		if i < t.current {
			missed += max(len(w.target)-len(w.typed), 0)
		}
	}
	return correct, wrong, extra, missed
}

// wordCount conta as palavras certas e as erradas. A em andamento só entra
// quando já está certa.
func (t *test) wordCount() (correct, wrong int) {
	for i, w := range t.words[:min(t.current+1, len(t.words))] {
		switch {
		case w.correct():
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
	for i, w := range t.words[:min(t.current+1, len(t.words))] {
		size := len(w.typed)
		if i < t.current {
			size++ // o espaço
		}
		all += size
		partial := i == t.current && len(w.typed) <= len(w.target) && slices.Equal(w.typed, w.target[:len(w.typed)])
		if w.correct() || partial {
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
