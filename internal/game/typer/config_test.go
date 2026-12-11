package typer

import "testing"

// O label é a chave dos recordes já gravados: mudar o formato os faria sumir.
func TestLabelIsTheStoredKey(t *testing.T) {
	check(t, choice{language: langPT, mode: modeTime, seconds: 30}.label(), "pt tempo 30s", "tempo")
	check(t, choice{language: langEN, mode: modeWords, words: 25}.label(), "en palavras 25", "palavras")
}
