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
	r := &soundRig{}
	r.sound = &Sound{
		enabled: enabled,
		beep:    func() { r.bells++ },
		warn:    func(text string) { r.warnings = append(r.warnings, text) },
	}
	if spawn != nil {
		r.sound.start = func(file string) (process, error) {
			r.files = append(r.files, file)
			return spawn(file)
		}
	}
	return r
}

func TestSoundDisabled(t *testing.T) {
	r := newSoundRig(false, func(string) (process, error) { return newFakeProcess(nil), nil })
	r.sound.Play(CueAte)
	if len(r.files) != 0 || r.bells != 0 {
		t.Errorf("som desativado tocou: %v, %d sinos", r.files, r.bells)
	}
}

func TestSoundBellWithoutAfplay(t *testing.T) {
	r := newSoundRig(true, nil)
	r.sound.Play(CueAte)
	r.sound.Play(CueDied)
	check(t, r.bells, 2, "sinos sem afplay")
}

func TestSoundFiles(t *testing.T) {
	r := newSoundRig(true, func(string) (process, error) {
		p := newFakeProcess(nil)
		close(p.release)
		return p, nil
	})
	for _, cue := range []Cue{CueAte, CueWon, CueDied} {
		r.sound.Play(cue)
	}
	r.sound.Finish(time.Second)
	want := []string{popSound, popSound, bassoSound}
	for i := range want {
		check(t, r.files[i], want[i], "arquivo de som")
	}
	check(t, r.bells, 0, "sinos com afplay")
	check(t, len(r.warnings), 0, "avisos")
}

func TestSoundSpawnFailureFallsBackToBell(t *testing.T) {
	r := newSoundRig(true, func(string) (process, error) { return nil, errors.New("sem afplay") })
	r.sound.Play(CueAte)
	check(t, r.bells, 1, "sino quando o afplay não abre")
	check(t, len(r.warnings), 0, "avisos")
}

func TestSoundWarnsOnce(t *testing.T) {
	r := newSoundRig(true, func(string) (process, error) {
		p := newFakeProcess(errors.New("exit status 1"))
		close(p.release)
		return p, nil
	})
	r.sound.Play(CueAte)
	r.sound.Play(CueAte)
	r.sound.Finish(time.Second)
	check(t, len(r.warnings), 1, "avisos de falha")
	check(t, r.warnings[0], soundFailed, "texto do aviso")
	check(t, len(r.sound.jobs), 0, "sons pendentes")
}

func TestSoundFinishTerminatesStuckProcess(t *testing.T) {
	stuck := newFakeProcess(nil)
	r := newSoundRig(true, func(string) (process, error) { return stuck, nil })
	r.sound.Play(CueAte)
	start := time.Now()
	r.sound.Finish(50 * time.Millisecond)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Finish demorou %v", elapsed)
	}
	if !stuck.killed {
		t.Error("o som travado não foi encerrado")
	}
	check(t, len(r.warnings), 0, "avisos ao encerrar um som travado")
	check(t, len(r.sound.jobs), 0, "sons pendentes")
}

func TestSoundReapsFinishedProcessOnNextPlay(t *testing.T) {
	first := newFakeProcess(errors.New("exit status 1"))
	close(first.release)
	r := newSoundRig(true, func(string) (process, error) { return first, nil })
	r.sound.Play(CueAte)
	deadline := time.Now().Add(time.Second)
	for len(r.warnings) == 0 && time.Now().Before(deadline) {
		r.sound.reap()
		time.Sleep(time.Millisecond)
	}
	check(t, len(r.warnings), 1, "aviso da falha recolhida")
}
