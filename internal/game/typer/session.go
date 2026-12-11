package typer

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/ui"
)

const (
	needCols, needRows = 30, 10
	refresh            = 200 * time.Millisecond // o relógio e o ppm na tela
	// os avisos cabem em needCols
	lostFocus   = "Cancelado: perdeu o foco."
	smallScreen = "Cancelado: tela pequena."
)

type state int

const (
	idle    state = iota // à espera da primeira tecla; as setas escolhem
	typing               // o relógio anda
	done                 // o resultado está na tela
	records              // a tela de recordes do modo escolhido
)

// deps são as dependências que os testes trocam.
type deps struct {
	now  func() time.Time
	rand func(n int) int
}

// Session é o typer de ponta a ponta: as opções, o teste, o resultado e a
// gravação dos recordes. Não toca no terminal além do canvas, e só a goroutine do
// jogo a usa.
type Session struct {
	canvas canvas.Canvas
	cfg    config.Values // a que foi lida: o que mudar dela é salvo ao sair
	save   func(config.Values) error
	store  *score.Store
	warn   func(string)
	now    func() time.Time
	rand   func(n int) int

	choice  choice
	option  int // a opção que ↑↓ trocam: idioma, modo ou valor
	test    *test
	state   state
	start   time.Time
	result  ui.TypingResult
	best    int
	hasBest bool
	pasting bool
	notice  string
	history history // o que a tela de recordes mostra
	lastID  int64   // o recorde do último teste; 0 se não foi gravado
}

func newSession(c canvas.Canvas, env game.Env, d deps) *Session {
	s := &Session{
		canvas: c,
		cfg:    env.Config,
		save:   env.SaveConfig,
		store:  env.Store,
		warn:   env.Warn,
		now:    d.now,
		rand:   d.rand,
		choice: choiceFrom(env.Config),
		option: 2,
	}
	if s.warn == nil {
		s.warn = func(string) {}
	}
	if s.rand == nil {
		s.rand = rand.IntN
	}
	s.reset()
	s.loadBest()
	return s
}

// Close salva a escolha, se a pessoa a mudou.
func (s *Session) Close() {
	changes := s.choice.changes(s.cfg)
	if len(changes) == 0 || s.save == nil {
		return
	}
	if err := s.save(changes); err != nil {
		s.warn("typer: a escolha não foi salva: " + err.Error())
	}
}

// Timeout é quanto falta para a tela mudar sozinha.
func (s *Session) Timeout() time.Duration {
	if s.state != typing {
		return time.Hour
	}
	if s.choice.mode == modeTime {
		return max(min(refresh, s.deadline().Sub(s.now())), 0)
	}
	return refresh
}

// Update encerra o teste cujo tempo acabou.
func (s *Session) Update() { s.expire() }

// Resize cancela o teste que a tela deixou de mostrar.
func (s *Session) Resize() {
	if !s.expire() && s.state == typing && !s.fits() {
		s.reset()
		s.notice = smallScreen
	}
}

// HandleEvent trata um evento; quit para sair do jogo.
func (s *Session) HandleEvent(ev input.Event) (quit bool) {
	switch ev.Kind {
	case input.Interrupt, input.EOF:
		return true
	case input.PasteStart, input.PasteEnd:
		s.pasting = ev.Kind == input.PasteStart
		return false
	case input.FocusIn:
		return false
	case input.FocusOut:
		if !s.expire() && s.state == typing && s.cfg.Bool("pause_on_focus_out") {
			s.reset()
			s.notice = lostFocus
		}
		return false
	}
	if s.pasting {
		return false
	}
	if !s.fits() {
		// sem teste na tela, o q do aviso de terminal pequeno vale
		return ev.Kind == input.Esc || ev.Kind == input.Char && (ev.Rune == 'q' || ev.Rune == 'Q')
	}
	// o laço trata o que está na fila antes do Update: a tecla pode chegar depois
	// do tempo, e então não conta
	if s.expire() {
		return false
	}
	s.notice = ""
	if ev.Kind == input.Records && (s.state == idle || s.state == done) {
		s.openRecords()
		return false
	}
	switch s.state {
	case idle:
		return s.idleKey(ev)
	case typing:
		s.typingKey(ev)
	case records:
		s.recordsKey(ev)
	case done:
		if ev.Kind == input.Tab || ev.Kind == input.Enter || ev.Kind == input.Esc {
			s.reset()
		}
	}
	return false
}

func (s *Session) idleKey(ev input.Event) (quit bool) {
	switch ev.Kind {
	case input.Esc:
		return true
	case input.Left:
		s.option = (s.option + 2) % 3
	case input.Right:
		s.option = (s.option + 1) % 3
	case input.Up:
		s.choose(1)
	case input.Down:
		s.choose(-1)
	case input.Tab:
		s.reset()
	case input.Char:
		if ev.Rune != ' ' {
			s.state, s.start = typing, s.now()
			s.typingKey(ev)
		}
	}
	return false
}

func (s *Session) typingKey(ev input.Event) {
	switch ev.Kind {
	case input.Esc, input.Tab:
		s.reset()
		return
	case input.Char:
		s.test.typeRune(ev.Rune)
	case input.Backspace:
		s.test.backspace()
	case input.DeleteWord:
		s.test.deleteWord()
	}
	if s.test.done() {
		s.finish(s.now().Sub(s.start))
	}
}

func (s *Session) choose(step int) {
	s.choice = s.choice.cycle(s.option, step)
	s.reset()
	s.loadBest()
}

// reset sorteia um texto novo e volta à espera.
func (s *Session) reset() {
	limit := 0
	if s.choice.mode == modeWords {
		limit = s.choice.words
	}
	s.test = newTest(wordList(s.choice.language), limit, s.rand)
	s.state, s.notice = idle, ""
}

func (s *Session) loadBest() { s.best, s.hasBest = s.store.BestOf(gameName, s.choice.label()) }

func (s *Session) deadline() time.Time {
	return s.start.Add(time.Duration(s.choice.seconds) * time.Second)
}

// expire encerra o teste por tempo que passou do prazo, e diz se encerrou.
func (s *Session) expire() bool {
	if s.state != typing || s.choice.mode != modeTime || s.now().Before(s.deadline()) {
		return false
	}
	s.finish(s.deadline().Sub(s.start))
	return true
}

// finish mostra o resultado e grava o recorde do teste completo.
func (s *Session) finish(elapsed time.Duration) {
	s.state = done
	r := ui.TypingResult{Mode: s.choice.label()}
	r.WPM, r.Raw, r.Accuracy = s.test.stats(elapsed)
	r.Correct, r.Wrong, r.Extra, r.Missed = s.test.letters()
	seconds := int(elapsed.Round(time.Second) / time.Second)
	if s.choice.mode == modeWords {
		r.Mode += fmt.Sprintf(" em %ds", seconds)
	}
	s.lastID = 0
	if r.WPM > 0 && s.store != nil {
		meta := recordMeta{
			Mode: s.choice.label(), Accuracy: r.Accuracy, Raw: r.Raw,
			CharsOK: r.Correct, CharsWrong: r.Wrong, CharsExtra: r.Extra, CharsMissed: r.Missed,
		}
		meta.WordsOK, meta.WordsWrong = s.test.wordCount()
		id, err := s.store.Record(gameName, r.WPM, seconds, meta)
		if err != nil {
			s.warn("typer: o recorde não foi gravado: " + err.Error())
		} else {
			s.lastID = id
			if !s.hasBest || r.WPM > s.best {
				r.NewBest = true
				s.best, s.hasBest = r.WPM, true
			}
		}
	}
	s.result = r
}

func (s *Session) fits() bool {
	cols, rows := s.canvas.Size()
	return cols >= needCols && rows >= needRows
}
