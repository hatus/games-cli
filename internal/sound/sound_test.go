package sound

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	soundlib "github.com/hatus/go-libs/sound"
)

// Ligado toca no volume do sistema; desligado, mudo.
func TestLibOptions(t *testing.T) {
	for enabled, want := range map[bool]int{true: soundlib.SystemVolume, false: 0} {
		warned := ""
		got := libOptions(Options{Enabled: enabled, Dir: "/s", Warn: func(text string) { warned = text }})
		got.Warn("x")
		if warned != "x" {
			t.Errorf("ligado=%v: aviso não repassado", enabled)
		}
		if got.Volume != want || got.Dir != "/s" || got.FailureMessage != soundFailed {
			t.Errorf("ligado=%v: %+v", enabled, got)
		}
	}
}

// Desligado não toca nem o sino; ligado sem .wav toca o sino.
func TestSetEnabled(t *testing.T) {
	bells := 0
	player := New(Options{Beep: func() { bells++ }, Warn: func(string) {}})
	player.Play(Died)
	player.SetEnabled(true)
	player.Play(Died)
	player.SetEnabled(false)
	player.Play(Died)
	if bells != 1 {
		t.Errorf("sinos: %d", bells)
	}
}

func TestEatStepStaysInRange(t *testing.T) {
	for step, want := range map[int]Effect{0: "eat1", 1: "eat1", 5: "eat5", EatSteps: "eat9", 99: "eat9"} {
		if got := Eat(step); got != want {
			t.Errorf("Eat(%d) = %s, esperava %s", step, got, want)
		}
	}
}

// Os arquivos versionados em sounds/ têm de existir e ser WAV.
func TestVersionedFiles(t *testing.T) {
	for _, effect := range All() {
		data, err := os.ReadFile(filepath.Join("..", "..", "sounds", string(effect)+".wav"))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) <= 44 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
			t.Fatalf("%s não é um WAV", effect)
		}
		if size := binary.LittleEndian.Uint32(data[4:8]); int(size) != len(data)-8 {
			t.Errorf("%s: tamanho no cabeçalho = %d, arquivo tem %d", effect, size, len(data))
		}
	}
}
