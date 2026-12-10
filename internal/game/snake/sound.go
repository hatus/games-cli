package snake

import (
	"os"
	"os/exec"
	"runtime"
	"time"
)

// Cue é o momento do jogo que tem som.
type Cue int

// Sons do jogo. Ate e Won tocam o mesmo som.
const (
	CueAte Cue = iota
	CueWon
	CueDied
)

const (
	afplayPath  = "/usr/bin/afplay"
	popSound    = "/System/Library/Sounds/Pop.aiff"
	bassoSound  = "/System/Library/Sounds/Basso.aiff"
	soundFailed = "não foi possível reproduzir o som do jogo"
)

// process é um som em andamento.
type process interface {
	Wait() error
	Terminate() error
}

// job é um som em andamento. Uma goroutine só dele espera o processo, grava o
// resultado em err e fecha done; ela não toca no estado do jogo.
type job struct {
	process process
	err     error
	done    chan struct{}
}

// Sound toca os sons: afplay no macOS, o sino do terminal no resto. Só a
// goroutine do jogo o usa.
type Sound struct {
	enabled bool
	start   func(file string) (process, error) // nil: só o sino
	beep    func()
	warn    func(string)
	warned  bool
	jobs    []*job
}

// newSound cria o som da partida. beep toca o sino do terminal, e warn recebe o
// aviso de falha (no máximo um).
func newSound(enabled bool, beep func(), warn func(string)) *Sound {
	s := &Sound{enabled: enabled, beep: beep, warn: warn}
	if _, err := os.Stat(afplayPath); runtime.GOOS == "darwin" && err == nil {
		s.start = startAfplay
	}
	return s
}

type command struct{ *exec.Cmd }

func (c command) Terminate() error { return c.Process.Kill() }

func startAfplay(file string) (process, error) {
	if _, err := os.Stat(file); err != nil {
		return nil, err
	}
	cmd := exec.Command(afplayPath, file) // sem saída: vai para /dev/null
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return command{cmd}, nil
}

// SetEnabled liga ou desliga os próximos sons.
func (s *Sound) SetEnabled(enabled bool) { s.enabled = enabled }

// Play toca o som do momento, sem esperar.
func (s *Sound) Play(cue Cue) {
	if !s.enabled {
		return
	}
	s.reap()
	if s.start != nil {
		file := popSound
		if cue == CueDied {
			file = bassoSound
		}
		if p, err := s.start(file); err == nil {
			j := &job{process: p, done: make(chan struct{})}
			go func() {
				j.err = p.Wait()
				close(j.done)
			}()
			s.jobs = append(s.jobs, j)
			return
		}
	}
	s.beep()
}

// reap recolhe os sons que já terminaram, sem esperar pelos outros.
func (s *Sound) reap() {
	var pending []*job
	for _, j := range s.jobs {
		select {
		case <-j.done:
			s.report(j.err)
		default:
			pending = append(pending, j)
		}
	}
	s.jobs = pending
}

func (s *Sound) report(err error) {
	if err != nil && !s.warned {
		s.warn(soundFailed)
		s.warned = true
	}
}

// Finish espera os sons terminarem por até grace; o que sobrar (afplay travado)
// é encerrado sem aviso de falha: morto à força, ele sai com erro.
func (s *Sound) Finish(grace time.Duration) {
	timeout := time.After(grace)
	for len(s.jobs) > 0 {
		select {
		case <-s.jobs[0].done:
			s.report(s.jobs[0].err)
			s.jobs = s.jobs[1:]
		case <-timeout:
			for _, j := range s.jobs {
				_ = j.process.Terminate()
				<-j.done
			}
			s.jobs = nil
		}
	}
}
