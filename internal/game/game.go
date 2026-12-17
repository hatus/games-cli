// Package game define o que o `games` precisa saber de cada jogo.
package game

import (
	"context"

	"github.com/gdamore/tcell/v3"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/score"
)

// Env é o que o `games` entrega a uma partida.
type Env struct {
	Config config.Values
	Store  *score.Store // nil: sem recordes
	// SaveConfig grava no <jogo>.yaml as chaves mudadas pela pessoa. nil: a
	// configuração é só leitura.
	SaveConfig func(changes config.Values) error
	// Warn guarda um aviso para depois de fechar a tela: o terminal está em modo
	// de jogo e o texto se perderia.
	Warn func(string)
	// SoundDir é onde estão os .wav; vazio: os jogos só tocam o sino.
	SoundDir string
}

// Game é um jogo do registro. Name casa com ^[a-z0-9][a-z0-9-]*$, não pode ser
// um subcomando do `games`, e Description cabe numa linha.
type Game struct {
	Name        string
	Description string
	Schema      []config.Field // chaves além das comuns a todos os jogos
	// Size devolve as colunas e linhas que o jogo usa num terminal de
	// termCols x termRows (`games size`). Pode passar disso: um tamanho fixo que não cabe devolve o
	// que precisa. nil: usa o terminal todo.
	Size func(cfg config.Values, termCols, termRows int) (cols, rows int)
	// Play joga numa tela já iniciada e volta quando a pessoa sai, a tela fecha
	// (EOF) ou ctx é cancelado. gone diz que a tela fechou: dela não vem mais
	// evento, e o menu não deve esperar por outro.
	Play func(ctx context.Context, screen tcell.Screen, env Env) (gone bool)
}
