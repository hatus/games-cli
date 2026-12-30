package sound

import (
	"os"
	"path/filepath"

	"github.com/hatus/go-libs/config/xdg"
)

// Dir é GAMES_CLI_SOUNDS, senão a pasta sounds no diretório de dados do XDG,
// onde o install.sh põe os arquivos. Sem caminho absoluto para o XDG, é vazio:
// só o sino.
func Dir() string {
	if dir := os.Getenv("GAMES_CLI_SOUNDS"); dir != "" {
		return dir
	}
	dir, err := xdg.DataDir("games-cli")
	if err != nil {
		return "" // sem o Join, que faria de "sounds" uma pasta do diretório atual
	}
	return filepath.Join(dir, "sounds")
}
