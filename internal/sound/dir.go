package sound

import (
	"os"
	"path/filepath"

	"github.com/hatus/games-cli/internal/xdg"
)

// Dir é GAMES_CLI_SOUNDS, senão a pasta sounds no diretório de dados do XDG,
// onde o install.sh põe os arquivos.
func Dir() string {
	if dir := os.Getenv("GAMES_CLI_SOUNDS"); dir != "" {
		return dir
	}
	return filepath.Join(xdg.DataDir(), "sounds")
}
