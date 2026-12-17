package sound

// Effect é o nome de um som: o arquivo é <dir>/<effect>.wav. Os arquivos vêm de
// scripts/sounds.
type Effect string

// Sons que os jogos usam.
const (
	Eat      Effect = "eat"
	LevelUp  Effect = "levelup"
	Died     Effect = "died"
	Record   Effect = "record"
	Finished Effect = "finish"
)

// All são todos os sons.
func All() []Effect { return []Effect{Eat, LevelUp, Died, Record, Finished} }
