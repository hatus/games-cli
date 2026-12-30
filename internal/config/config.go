// Package config monta a configuração dos jogos sobre o go-libs/config: padrões
// do código, depois games.yaml, depois <jogo>.yaml, com as chaves comuns a todos
// os jogos.
package config

import (
	"os"
	"slices"

	lib "github.com/hatus/go-libs/config"
	"github.com/hatus/go-libs/config/xdg"
)

// Kind, Field e Values são os do go-libs.
type (
	Kind   = lib.Kind
	Field  = lib.Field
	Values = lib.Values
)

// Tipos aceitos.
const (
	String = lib.String
	Int    = lib.Int
	Bool   = lib.Bool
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

// Dir é o diretório da config: GAMES_CLI_CONF, senão o XDG. Sem caminho absoluto
// para o XDG, é vazio: nada é lido nem gravado.
func Dir() string {
	if dir := os.Getenv("GAMES_CLI_CONF"); dir != "" {
		return dir
	}
	dir, _ := xdg.ConfigDir("games-cli") // com erro, dir é vazio
	return dir
}

// Load lê games.yaml e <game>.yaml de dir sobre os padrões de schema e Common.
// dir vazio não lê nada; game vazio lê só o games.yaml.
func Load(dir, game string, schema []Field) (Values, []string) {
	names := []string{"games"}
	if game != "" {
		names = append(names, game)
	}
	return lib.Load(dir, names, slices.Concat(Common, schema))
}

// Save grava em <dir>/<game>.yaml as chaves de changes e só elas, como o
// go-libs/config.
func Save(dir, game string, schema []Field, changes Values) error {
	return lib.Save(dir, game, slices.Concat(Common, schema), changes)
}

// SaveReason é o motivo curto de uma falha de Save, para mostrar na tela.
func SaveReason(err error) string { return lib.SaveReason(err) }
