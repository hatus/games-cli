package sound

import (
	"fmt"

	soundlib "github.com/hatus/go-libs/sound"
)

// Effect é o nome de um som: o arquivo é <dir>/<effect>.wav. Os arquivos vêm de
// scripts/sounds.
type Effect = soundlib.Effect

// Sons que os jogos usam.
const (
	LevelUp  Effect = "levelup"
	Died     Effect = "died"
	Record   Effect = "record"
	Finished Effect = "finish"
	Snap     Effect = "snap" // uma peça que encaixa
)

// EatSteps são os tons do som de comer: um por fruta seguida dentro do nível.
// São 9 porque no padrão o nível tem 10 frutas, e a 10ª toca o som de nível.
const EatSteps = 9

// Eat é o som da step-ésima fruta seguida, a partir de 1. O tom sobe até
// EatSteps e fica nele.
func Eat(step int) Effect {
	return Effect(fmt.Sprintf("eat%d", min(max(step, 1), EatSteps)))
}

// All são todos os sons.
func All() []Effect {
	effects := []Effect{LevelUp, Died, Record, Finished, Snap}
	for step := 1; step <= EatSteps; step++ {
		effects = append(effects, Eat(step))
	}
	return effects
}
