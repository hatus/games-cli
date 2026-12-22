// Command sounds sintetiza os efeitos dos jogos em WAV (PCM de 16 bits, mono).
// A conta é toda em inteiros: o mesmo arquivo sai em qualquer máquina.
//
// Uso: go run ./scripts/sounds <dir>   (make sounds)
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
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

// O "blup" de comer: uma triangular que sobe de eatFrom a eatTo Hz e some.
const (
	eatFrom   = 300
	eatTo     = 1200
	eatMillis = 90
	eatLevel  = 24000
)

// A subida de nível: uma cascata de "blups" que termina num acorde.
const (
	cascadeStepMillis = 45 // entre o começo de um "blup" e o do seguinte
	cascadeMillis     = 70
	cascadeLevel      = 18000
	cascadeRise       = 4 // o "blup" termina nesse múltiplo da frequência inicial
	chordAtMillis     = 240
	chordMillis       = 420
	chordLevel        = 6500 // por nota
)

// O encaixe de uma peça: um clique agudo e, logo atrás, um corpo grave que desce.
var (
	snapClick = glide{from: 2400, to: 1200, millis: 14, level: 9000, decay: 2}
	snapBody  = glide{from: 420, to: 170, millis: 85, level: 21000, decay: 3}
)

const snapBodyAtMillis = 8

var (
	cascadeFreqs = []int{300, 375, 450, 600, 750}
	chordFreqs   = []int{1047, 1319, 1568, 2093}
)

const (
	glideAttack  = sampleRate * 2 / 1000
	glideRelease = sampleRate * 6 / 1000
)

// glide é um tom triangular que desliza de from a to Hz enquanto some; decay é o
// expoente do sumiço (1 é linear).
type glide struct{ from, to, millis, level, decay int }

// layer é um trecho que começa em atMillis dentro de um som.
type layer struct {
	atMillis int
	samples  []int16
}

// ratio multiplica as frequências do "blup".
type ratio struct{ num, den int }

// eatRatios sobem a escala, um tom por fruta seguida.
var eatRatios = [sound.EatSteps]ratio{{1, 1}, {9, 8}, {5, 4}, {3, 2}, {5, 3}, {2, 1}, {9, 4}, {5, 2}, {3, 1}}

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
	for name, samples := range render() {
		data, err := encode(samples)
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

// render são as amostras de todos os sons.
func render() map[sound.Effect][]int16 {
	rendered := map[sound.Effect][]int16{sound.LevelUp: levelUp(), sound.Snap: snap()}
	for name, sfx := range effects() {
		rendered[name] = synthesize(sfx)
	}
	for i, step := range eatRatios {
		rendered[sound.Eat(i+1)] = bubble(step)
	}
	return rendered
}

func bubble(step ratio) []int16 {
	from, to := eatFrom*step.num/step.den, eatTo*step.num/step.den
	return glide{from: from, to: to, millis: eatMillis, level: eatLevel, decay: 2}.samples()
}

func levelUp() []int16 {
	var layers []layer
	for i, freq := range cascadeFreqs {
		drop := glide{from: freq, to: freq * cascadeRise, millis: cascadeMillis, level: cascadeLevel, decay: 2}
		layers = append(layers, layer{i * cascadeStepMillis, drop.samples()})
	}
	for _, freq := range chordFreqs {
		tone := glide{from: freq, to: freq, millis: chordMillis, level: chordLevel, decay: 1}
		layers = append(layers, layer{chordAtMillis, tone.samples()})
	}
	return mix(layers)
}

func snap() []int16 {
	return mix([]layer{{0, snapClick.samples()}, {snapBodyAtMillis, snapBody.samples()}})
}

func (g glide) samples() []int16 {
	samples := make([]int16, sampleRate*g.millis/1000)
	total, phase := len(samples), 0
	for i := range samples {
		phase = (phase + g.from + (g.to-g.from)*i/total) % sampleRate
		left, whole := 1, 1
		for range g.decay {
			left, whole = left*(total-i), whole*total
		}
		value := triangleWave(phase, g.level) * left / whole
		gain := envelope(i, total, glideAttack, glideRelease)
		samples[i] = int16(value * gain / glideRelease) //nolint:gosec // |value| <= g.level
	}
	return samples
}

// mix soma os trechos, cortando o que passar do limite de 16 bits.
func mix(layers []layer) []int16 {
	var sum []int
	for _, part := range layers {
		start := sampleRate * part.atMillis / 1000
		if end := start + len(part.samples); end > len(sum) {
			sum = append(sum, make([]int, end-len(sum))...)
		}
		for i, value := range part.samples {
			sum[start+i] += int(value)
		}
	}
	samples := make([]int16, len(sum))
	for i, value := range sum {
		samples[i] = int16(max(math.MinInt16, min(math.MaxInt16, value))) //nolint:gosec // limitado acima
	}
	return samples
}

func synthesize(sfx effect) []int16 {
	var samples []int16
	for _, tone := range sfx.notes {
		total := sampleRate * tone.ms / 1000
		for i := range total {
			value := oscillate(sfx.shape, i*tone.freq%sampleRate)
			samples = append(samples, int16(value*envelope(i, total, attackSamples, releaseSamples)/releaseSamples)) //nolint:gosec // |value| <= triangleLevel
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
		return triangleWave(phase, triangleLevel)
	}
	if phase < sampleRate/2 {
		return squareLevel
	}
	return -squareLevel
}

// triangleWave é a onda triangular de amplitude level na fase phase.
func triangleWave(phase, level int) int {
	rise := 4 * level * phase / sampleRate
	if rise > 2*level {
		rise = 4*level - rise
	}
	return rise - level
}

// envelope é o ganho da amostra i, de 0 a release: sobe nas primeiras attack
// amostras e desce nas últimas release.
func envelope(i, total, attack, release int) int {
	return min(i*release/attack, total-i, release)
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
