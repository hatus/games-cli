package blocks

import "github.com/hatus/games-cli/internal/config"

// soundKey é a chave do som em blocks.yaml.
const soundKey = "sound"

// Schema são as chaves de blocks.yaml, além das comuns a todos os jogos.
func Schema() []config.Field {
	return []config.Field{{Key: soundKey, Kind: config.Bool, Default: true}}
}

// size é a tela que o jogo usa num terminal de termCols x termRows. Se nenhum
// layout cabe, devolve o que o menor dos largos precisa.
func size(_ config.Values, termCols, termRows int) (cols, rows int) {
	plan, ok := layoutFor(termCols, termRows)
	if !ok {
		plan = wideLayout(1)
	}
	return plan.cols, plan.rows
}
