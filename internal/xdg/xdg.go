// Package xdg resolve os diretórios do games-cli segundo o XDG.
package xdg

import (
	"os"
	"path/filepath"
)

// DataDir é $XDG_DATA_HOME/games-cli, senão ~/.local/share/games-cli.
func DataDir() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	return filepath.Join(base, "games-cli")
}
