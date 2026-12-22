package score

import (
	"errors"
	"testing"
)

func TestBestIsBeatenBy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		best   Best
		points int
		want   bool
	}{
		{"primeira partida", Best{}, 1, true},
		{"primeira partida sem pontos", Best{}, 0, false},
		{"acima", Best{Points: 5, Exists: true}, 6, true},
		{"empate", Best{Points: 5, Exists: true}, 5, false},
		{"abaixo", Best{Points: 5, Exists: true}, 4, false},
		{"zero depois de zero", Best{Exists: true}, 0, false},
		{"leitura falhou", Best{Err: errors.New("banco fechado")}, 9, false},
	} {
		if got := tc.best.IsBeatenBy(tc.points); got != tc.want {
			t.Errorf("%s: %v, quero %v", tc.name, got, tc.want)
		}
	}
}
