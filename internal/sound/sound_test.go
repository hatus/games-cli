package sound

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// fakeProcess é um som que termina quando o teste manda, ou ao ser encerrado.
type fakeProcess struct {
	release chan struct{}
	err     error
	killed  bool
}

func newFakeProcess(err error) *fakeProcess {
	return &fakeProcess{release: make(chan struct{}), err: err}
}

// finished é um som que já terminou.
func finished(err error) *fakeProcess {
	p := newFakeProcess(err)
	close(p.release)
	return p
}

func (p *fakeProcess) Wait() error {
	<-p.release
	if p.killed {
		return errors.New("signal: killed")
	}
	return p.err
}

func (p *fakeProcess) Terminate() error {
	p.killed = true
	close(p.release)
	return nil
}

// rig é um Player com o programa e o sino trocados por fakes.
type rig struct {
	player   *Player
	dir      string
	argvs    [][]string
	bells    int
	warnings []string
}

type rigOptions struct {
	disabled  bool
	goos      string   // vazio: linux
	installed []string // programas que o lookPath acha; nil: todos
	spawn     func() (process, error)
}

// newRig cria um Player com os arquivos de todos os sons num diretório temporário.
func newRig(t *testing.T, o rigOptions) *rig {
	t.Helper()
	testRig := &rig{dir: t.TempDir()}
	for _, effect := range All() {
		if err := os.WriteFile(testRig.file(effect), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if o.goos == "" {
		o.goos = "linux"
	}
	testRig.player = newPlayer(Options{
		Enabled: !o.disabled,
		Dir:     testRig.dir,
		Beep:    func() { testRig.bells++ },
		Warn:    func(text string) { testRig.warnings = append(testRig.warnings, text) },
	}, deps{
		goos: o.goos,
		lookPath: func(name string) (string, error) {
			if o.installed != nil && !slices.Contains(o.installed, name) {
				return "", errors.New("não instalado")
			}
			return name, nil
		},
		start: func(argv []string) (process, error) {
			testRig.argvs = append(testRig.argvs, argv)
			if o.spawn == nil {
				return finished(nil), nil
			}
			return o.spawn()
		},
	})
	return testRig
}

func (r *rig) file(effect Effect) string { return filepath.Join(r.dir, string(effect)+".wav") }

func TestDisabled(t *testing.T) {
	testRig := newRig(t, rigOptions{disabled: true})
	testRig.player.Play(Eat(1))
	if len(testRig.argvs) != 0 || testRig.bells != 0 {
		t.Errorf("som desativado tocou: %v, %d sinos", testRig.argvs, testRig.bells)
	}
}

func TestPlayerChoice(t *testing.T) {
	cases := []struct {
		name      string
		goos      string
		installed []string
		want      []string // sem o arquivo; nil: sino
	}{
		{"darwin", "darwin", nil, []string{"/usr/bin/afplay"}},
		{"linux com PipeWire", "linux", nil, []string{"pw-play"}},
		{"linux com PulseAudio", "linux", []string{"paplay", "aplay"}, []string{"paplay"}},
		{"linux só com ALSA", "linux", []string{"aplay"}, []string{"aplay", "-q"}},
		{"linux sem player", "linux", []string{}, nil},
		{"darwin sem afplay", "darwin", []string{}, nil},
		{"outro sistema", "plan9", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testRig := newRig(t, rigOptions{goos: tc.goos, installed: tc.installed})
			testRig.player.Play(Eat(1))
			testRig.player.Finish(time.Second)
			if tc.want == nil {
				if len(testRig.argvs) != 0 || testRig.bells != 1 {
					t.Errorf("esperava só o sino: %v, %d sinos", testRig.argvs, testRig.bells)
				}
				return
			}
			want := append(slices.Clone(tc.want), testRig.file(Eat(1)))
			if len(testRig.argvs) != 1 || !slices.Equal(testRig.argvs[0], want) || testRig.bells != 0 {
				t.Errorf("comando = %v, %d sinos; esperava %v", testRig.argvs, testRig.bells, want)
			}
		})
	}
}

func TestEachEffectHasItsFile(t *testing.T) {
	testRig := newRig(t, rigOptions{})
	for _, effect := range All() {
		testRig.player.Play(effect)
	}
	testRig.player.Finish(time.Second)
	for i, effect := range All() {
		if got := testRig.argvs[i][1]; got != testRig.file(effect) {
			t.Errorf("arquivo de %s = %s", effect, got)
		}
	}
}

func TestBellWithoutFile(t *testing.T) {
	testRig := newRig(t, rigOptions{})
	if err := os.Remove(testRig.file(Died)); err != nil {
		t.Fatal(err)
	}
	testRig.player.Play(Died)
	if len(testRig.argvs) != 0 || testRig.bells != 1 {
		t.Errorf("sem arquivo: %v, %d sinos", testRig.argvs, testRig.bells)
	}
}

func TestSpawnFailureFallsBackToBell(t *testing.T) {
	testRig := newRig(t, rigOptions{spawn: func() (process, error) { return nil, errors.New("sem player") }})
	testRig.player.Play(Eat(1))
	if testRig.bells != 1 || len(testRig.warnings) != 0 {
		t.Errorf("%d sinos, avisos %v", testRig.bells, testRig.warnings)
	}
}

func TestWarnsOnce(t *testing.T) {
	testRig := newRig(t, rigOptions{spawn: func() (process, error) { return finished(errors.New("exit status 1")), nil }})
	testRig.player.Play(Eat(1))
	testRig.player.Play(Eat(1))
	testRig.player.Finish(time.Second)
	if len(testRig.warnings) != 1 || testRig.warnings[0] != soundFailed {
		t.Errorf("avisos = %v", testRig.warnings)
	}
	if len(testRig.player.jobs) != 0 {
		t.Errorf("sons pendentes: %d", len(testRig.player.jobs))
	}
}

// Um player que abre e falha (pw-play sem sessão de áudio) não é mais chamado.
func TestBellAfterPlayerFailure(t *testing.T) {
	testRig := newRig(t, rigOptions{spawn: func() (process, error) { return finished(errors.New("exit status 1")), nil }})
	testRig.player.Play(Eat(1))
	testRig.player.Finish(time.Second)
	testRig.player.Play(Eat(1))
	if len(testRig.argvs) != 1 || testRig.bells != 1 {
		t.Errorf("depois da falha: %d chamadas ao player, %d sinos", len(testRig.argvs), testRig.bells)
	}
}

func TestFinishTerminatesStuckProcess(t *testing.T) {
	stuck := newFakeProcess(nil)
	testRig := newRig(t, rigOptions{spawn: func() (process, error) { return stuck, nil }})
	testRig.player.Play(Eat(1))
	start := time.Now()
	testRig.player.Finish(50 * time.Millisecond)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Finish demorou %v", elapsed)
	}
	if !stuck.killed {
		t.Error("o som travado não foi encerrado")
	}
	if len(testRig.warnings) != 0 || len(testRig.player.jobs) != 0 {
		t.Errorf("avisos %v, %d sons pendentes", testRig.warnings, len(testRig.player.jobs))
	}
}

func TestReapsFinishedProcessOnNextPlay(t *testing.T) {
	testRig := newRig(t, rigOptions{spawn: func() (process, error) { return finished(errors.New("exit status 1")), nil }})
	testRig.player.Play(Eat(1))
	deadline := time.Now().Add(time.Second)
	for len(testRig.warnings) == 0 && time.Now().Before(deadline) {
		testRig.player.reap()
		time.Sleep(time.Millisecond)
	}
	if len(testRig.warnings) != 1 {
		t.Errorf("aviso da falha recolhida: %v", testRig.warnings)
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
