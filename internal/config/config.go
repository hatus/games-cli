// Package config monta a configuração dos jogos sobre o cli-kit/config: padrões
// do código, depois games.yaml, depois <jogo>.yaml, com as chaves comuns a todos
// os jogos.
package config

import (
	"os"
	"slices"

	kit "github.com/hatus/cli-kit/config"
	"github.com/hatus/cli-kit/xdg"
)

// Kind, Field e Values são os do cli-kit.
type (
	Kind   = kit.Kind
	Field  = kit.Field
	Values = kit.Values
)

// Tipos aceitos.
const (
	String = kit.String
	Int    = kit.Int
	Bool   = kit.Bool
)

// Chaves de todos os jogos.
const (
	ResumeSecondsKey   = "resume_seconds"
	PauseOnFocusOutKey = "pause_on_focus_out"
)

// Common são as chaves de todos os jogos. Um jogo pode sobrepor o padrão.
var Common = []Field{
	{Key: ResumeSecondsKey, Kind: Int, Default: 3, Min: 0, Max: 10},
	{Key: PauseOnFocusOutKey, Kind: Bool, Default: true},
}

// Dir é o diretório da config: GAMES_CLI_CONF, senão o XDG.
func Dir() string {
	if dir := os.Getenv("GAMES_CLI_CONF"); dir != "" {
		return dir
	}
	return xdg.ConfigDir("games-cli")
}

// Load lê games.yaml e <game>.yaml de dir sobre os padrões de schema e Common.
// dir vazio não lê nada; game vazio lê só o games.yaml.
func Load(dir, game string, schema []Field) (Values, []string) {
	return kit.Load(dir, []string{"games", game}, slices.Concat(Common, schema))
}

// Save grava em <dir>/<game>.yaml as chaves de changes e só elas, como o
// cli-kit/config.
func Save(dir, game string, schema []Field, changes Values) error {
	return kit.Save(dir, game, slices.Concat(Common, schema), changes)
}

// SaveReason é o motivo curto de uma falha de Save, para mostrar na tela.
func SaveReason(err error) string { return kit.SaveReason(err) }
