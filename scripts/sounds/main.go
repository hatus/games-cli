// Command sounds sintetiza os efeitos dos jogos em WAV (PCM de 16 bits, mono).
// A conta é toda em inteiros: o mesmo arquivo sai em qualquer máquina.
//
// Uso: go run ./scripts/sounds <dir>   (make sounds)
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hatus/games-cli/internal/sound"
)

const (
	sampleRate     = 22050
	bytesPerSample = 2
	attackSamples  = sampleRate * 4 / 1000  // evita o estalo no começo da nota
	releaseSamples = sampleRate * 25 / 1000 // e no fim
	squareLevel    = 7000                   // a quadrada soa mais forte que a triangular
	triangleLevel  = 15000
)

type shape int

const (
	square shape = iota
	triangle
)

// note é uma nota: freq em Hz (0 é silêncio) e duração em milissegundos.
type note struct{ freq, ms int }

type effect struct {
	shape shape
	notes []note
}

func effects() map[sound.Effect]effect {
	return map[sound.Effect]effect{
		sound.Eat:      {square, []note{{659, 35}, {988, 55}}},
		sound.LevelUp:  {square, []note{{523, 70}, {659, 70}, {784, 70}, {1047, 150}}},
		sound.Died:     {triangle, []note{{392, 110}, {311, 110}, {247, 110}, {196, 260}}},
		sound.Record:   {square, []note{{523, 80}, {659, 80}, {784, 80}, {1047, 140}, {0, 50}, {784, 80}, {1047, 260}}},
		sound.Finished: {triangle, []note{{784, 100}, {523, 220}}},
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: sounds <dir>")
		os.Exit(2)
	}
	if err := write(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "sounds:", err)
		os.Exit(1)
	}
}

func write(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	for name, sfx := range effects() {
		data, err := encode(synthesize(sfx))
		if err != nil {
			return err
		}
		path := filepath.Join(dir, string(name)+".wav")
		if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // asset público do repo
			return err
		}
	}
	return nil
}

func synthesize(sfx effect) []int16 {
	var samples []int16
	for _, tone := range sfx.notes {
		total := sampleRate * tone.ms / 1000
		for i := range total {
			value := oscillate(sfx.shape, i*tone.freq%sampleRate)
			samples = append(samples, int16(value*envelope(i, total)/releaseSamples)) //nolint:gosec // |value| <= triangleLevel
		}
	}
	return samples
}

// oscillate é o valor da onda na fase phase, de 0 a sampleRate-1. A fase 0 vale
// 0 em qualquer nota: a de freq 0 (silêncio) não sai dela e fica muda; as outras
// passam por ela e ganham uma amostra zerada.
func oscillate(form shape, phase int) int {
	if phase == 0 {
		return 0
	}
	if form == triangle {
		rise := 4 * triangleLevel * phase / sampleRate
		if rise > 2*triangleLevel {
			rise = 4*triangleLevel - rise
		}
		return rise - triangleLevel
	}
	if phase < sampleRate/2 {
		return squareLevel
	}
	return -squareLevel
}

// envelope é o ganho da amostra i, de 0 a releaseSamples.
func envelope(i, total int) int {
	attack := i * releaseSamples / attackSamples
	return min(attack, total-i, releaseSamples)
}

// encode monta o arquivo WAV.
func encode(samples []int16) ([]byte, error) {
	dataSize := len(samples) * bytesPerSample
	header := []any{
		[]byte("RIFF"), uint32(36 + dataSize), []byte("WAVE"), //nolint:gosec // poucos KB
		[]byte("fmt "), uint32(16), uint16(1), uint16(1), // PCM, mono
		uint32(sampleRate), uint32(sampleRate * bytesPerSample), uint16(bytesPerSample), uint16(8 * bytesPerSample),
		[]byte("data"), uint32(dataSize), samples, //nolint:gosec // poucos KB
	}
	var out bytes.Buffer
	for _, field := range header {
		if err := binary.Write(&out, binary.LittleEndian, field); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}
