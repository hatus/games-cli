package score

// Best é o recorde que um jogo leu do banco, e a regra de quando uma partida o bate.
type Best struct {
	Points int
	Exists bool  // falso se ainda não há partidas
	Err    error // a leitura falhou: não se sabe o recorde, e ninguém pode batê-lo
}

// NewBest junta o que Store.Best e Store.BestByMode devolvem.
func NewBest(points int, exists bool, err error) Best {
	return Best{Points: points, Exists: exists, Err: err}
}

// IsBeatenBy diz se points é um recorde novo. Empatar não é, nem fazer zero ponto.
func (b Best) IsBeatenBy(points int) bool {
	return b.Err == nil && points > 0 && (!b.Exists || points > b.Points)
}
