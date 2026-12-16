package snake

import (
	"errors"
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

// soundRig é um Sound com o afplay e o sino trocados por fakes.
type soundRig struct {
	sound    *Sound
	files    []string
	bells    int
	warnings []string
}

func newSoundRig(enabled bool, spawn func(file string) (process, error)) *soundRig {
	testRig := &soundRig{}
	testRig.sound = &Sound{
		isEnabled: enabled,
		beep:      func() { testRig.bells++ },
		warn:      func(text string) { testRig.warnings = append(testRig.warnings, text) },
	}
	if spawn != nil {
		testRig.sound.start = func(file string) (process, error) {
			testRig.files = append(testRig.files, file)
			return spawn(file)
		}
	}
	return testRig
}

func TestSoundDisabled(t *testing.T) {
	testRig := newSoundRig(false, func(string) (process, error) { return newFakeProcess(nil), nil })
	testRig.sound.Play(CueAte)
	if len(testRig.files) != 0 || testRig.bells != 0 {
		t.Errorf("som desativado tocou: %v, %d sinos", testRig.files, testRig.bells)
	}
}

func TestSoundBellWithoutAfplay(t *testing.T) {
	testRig := newSoundRig(true, nil)
	testRig.sound.Play(CueAte)
	testRig.sound.Play(CueDied)
	check(t, testRig.bells, 2, "sinos sem afplay")
}

func TestSoundFiles(t *testing.T) {
	testRig := newSoundRig(true, func(string) (process, error) {
		p := newFakeProcess(nil)
		close(p.release)
		return p, nil
	})
	for _, cue := range []Cue{CueAte, CueWon, CueDied, CueLevelUp, CueRecord} {
		testRig.sound.Play(cue)
	}
	testRig.sound.Finish(time.Second)
	want := []string{popSound, popSound, bassoSound, glassSound, heroSound}
	for i := range want {
		check(t, testRig.files[i], want[i], "arquivo de som")
	}
	check(t, testRig.bells, 0, "sinos com afplay")
	check(t, len(testRig.warnings), 0, "avisos")
}

func TestSoundSpawnFailureFallsBackToBell(t *testing.T) {
	testRig := newSoundRig(true, func(string) (process, error) { return nil, errors.New("sem afplay") })
	testRig.sound.Play(CueAte)
	check(t, testRig.bells, 1, "sino quando o afplay não abre")
	check(t, len(testRig.warnings), 0, "avisos")
}

func TestSoundWarnsOnce(t *testing.T) {
	testRig := newSoundRig(true, func(string) (process, error) {
		p := newFakeProcess(errors.New("exit status 1"))
		close(p.release)
		return p, nil
	})
	testRig.sound.Play(CueAte)
	testRig.sound.Play(CueAte)
	testRig.sound.Finish(time.Second)
	check(t, len(testRig.warnings), 1, "avisos de falha")
	check(t, testRig.warnings[0], soundFailed, "texto do aviso")
	check(t, len(testRig.sound.jobs), 0, "sons pendentes")
}

func TestSoundFinishTerminatesStuckProcess(t *testing.T) {
	stuck := newFakeProcess(nil)
	testRig := newSoundRig(true, func(string) (process, error) { return stuck, nil })
	testRig.sound.Play(CueAte)
	start := time.Now()
	testRig.sound.Finish(50 * time.Millisecond)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Finish demorou %v", elapsed)
	}
	if !stuck.killed {
		t.Error("o som travado não foi encerrado")
	}
	check(t, len(testRig.warnings), 0, "avisos ao encerrar um som travado")
	check(t, len(testRig.sound.jobs), 0, "sons pendentes")
}

func TestSoundReapsFinishedProcessOnNextPlay(t *testing.T) {
	first := newFakeProcess(errors.New("exit status 1"))
	close(first.release)
	testRig := newSoundRig(true, func(string) (process, error) { return first, nil })
	testRig.sound.Play(CueAte)
	deadline := time.Now().Add(time.Second)
	for len(testRig.warnings) == 0 && time.Now().Before(deadline) {
		testRig.sound.reap()
		time.Sleep(time.Millisecond)
	}
	check(t, len(testRig.warnings), 1, "aviso da falha recolhida")
}
