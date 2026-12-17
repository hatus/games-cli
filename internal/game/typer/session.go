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
	"github.com/hatus/games-cli/internal/sound"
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
	rand func(bound int) int
	beep func()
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
	rand   func(bound int) int
	sound  *sound.Player

	choice        choice
	option        optionField // a opção que ↑↓ trocam
	test          *test
	state         state
	start         time.Time
	result        ui.TypingResult
	best          int
	hasBest       bool
	isBestUnknown bool // a leitura do recorde falhou: nenhum teste pode se dizer recorde
	hasWarnedBest bool // a falha ao ler o recorde já virou aviso: só um por sessão
	isPasting     bool
	notice        string
	history       history // o que a tela de recordes mostra
	lastID        int64   // o recorde do último teste; 0 se não foi gravado
}

func newSession(canvas canvas.Canvas, env game.Env, dependencies deps) *Session {
	session := &Session{
		canvas: canvas,
		cfg:    env.Config,
		save:   env.SaveConfig,
		store:  env.Store,
		warn:   env.Warn,
		now:    dependencies.now,
		rand:   dependencies.rand,
		choice: choiceFrom(env.Config),
		option: amountField,
	}
	if session.warn == nil {
		session.warn = func(string) {}
	}
	if session.rand == nil {
		session.rand = rand.IntN
	}
	session.sound = sound.New(sound.Options{
		Enabled: env.Config.Bool(soundKey), Dir: env.SoundDir, Beep: dependencies.beep, Warn: session.warn,
	})
	session.reset()
	session.loadBest()
	return session
}

// Close salva a escolha, se a pessoa a mudou, e espera o som terminar.
func (s *Session) Close() {
	s.saveChoice()
	s.sound.Finish(2 * time.Second)
}

func (s *Session) saveChoice() {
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
func (s *Session) HandleEvent(event input.Event) (quit bool) {
	switch event.Kind {
	case input.Interrupt, input.EOF:
		return true
	case input.PasteStart, input.PasteEnd, input.FocusIn, input.FocusOut:
		s.terminalEvent(event.Kind)
		return false
	}
	if s.isPasting {
		return false
	}
	if !s.fits() {
		// sem teste na tela, o q do aviso de terminal pequeno vale
		isQuitRune := event.Kind == input.Char && (event.Rune == 'q' || event.Rune == 'Q')
		return event.Kind == input.Esc || isQuitRune
	}
	// o laço trata o que está na fila antes do Update: a tecla pode chegar depois
	// do tempo, e então não conta
	if s.expire() {
		return false
	}
	s.notice = ""
	return s.keyEvent(event)
}

// terminalEvent trata o que não é tecla: colagem e foco.
func (s *Session) terminalEvent(kind input.Kind) {
	switch kind {
	case input.PasteStart, input.PasteEnd:
		s.isPasting = kind == input.PasteStart
	case input.FocusOut:
		if !s.expire() && s.state == typing && s.cfg.Bool(config.PauseOnFocusOutKey) {
			s.reset()
			s.notice = lostFocus
		}
	}
}

// keyEvent entrega a tecla à tela em que a pessoa está.
func (s *Session) keyEvent(event input.Event) (quit bool) {
	canOpenRecords := s.state == idle || s.state == done
	if event.Kind == input.Records && canOpenRecords {
		s.openRecords()
		return false
	}
	switch s.state {
	case idle:
		return s.idleKey(event)
	case typing:
		s.typingKey(event)
	case records:
		s.recordsKey(event)
	case done:
		if event.Kind == input.Tab || event.Kind == input.Enter || event.Kind == input.Esc {
			s.reset()
		}
	}
	return false
}

func (s *Session) idleKey(event input.Event) (quit bool) {
	switch event.Kind {
	case input.Esc:
		return true
	case input.Left:
		s.option = (s.option + optionFields - 1) % optionFields
	case input.Right:
		s.option = (s.option + 1) % optionFields
	case input.Up:
		s.choose(1)
	case input.Down:
		s.choose(-1)
	case input.Tab:
		s.reset()
	case input.Char:
		if event.Rune != ' ' {
			s.state, s.start = typing, s.now()
			s.typingKey(event)
		}
	}
	return false
}

func (s *Session) typingKey(event input.Event) {
	switch event.Kind {
	case input.Esc, input.Tab:
		s.reset()
		return
	case input.Char:
		s.test.typeRune(event.Rune)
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

func (s *Session) loadBest() {
	var err error
	s.best, s.hasBest, err = s.store.BestByMode(gameName, s.choice.label())
	s.isBestUnknown = err != nil
	if err != nil && !s.hasWarnedBest {
		s.warn("typer: " + err.Error())
		s.hasWarnedBest = true
	}
}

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
	result := ui.TypingResult{Mode: s.choice.label()}
	result.WPM, result.Raw, result.Accuracy = s.test.stats(elapsed)
	result.Correct, result.Wrong, result.Extra, result.Missed = s.test.letters()
	seconds := int(elapsed.Round(time.Second) / time.Second)
	if s.choice.mode == modeWords {
		result.Mode += fmt.Sprintf(" em %ds", seconds)
	}
	s.lastID = 0
	if result.WPM > 0 && s.store != nil {
		result.NewBest = s.saveRecord(result, seconds)
	}
	s.result = result
	s.sound.Play(endEffect(result))
}

// endEffect é o som do fim do teste: o recorde vale mais que o fim.
func endEffect(result ui.TypingResult) sound.Effect {
	if result.NewBest {
		return sound.Record
	}
	return sound.Finished
}

// saveRecord grava o resultado e diz se é o novo recorde do modo.
func (s *Session) saveRecord(result ui.TypingResult, seconds int) (isNewBest bool) {
	meta := recordMeta{
		Mode: s.choice.label(), Accuracy: result.Accuracy, Raw: result.Raw,
		CharsOK: result.Correct, CharsWrong: result.Wrong, CharsExtra: result.Extra, CharsMissed: result.Missed,
	}
	meta.WordsOK, meta.WordsWrong = s.test.wordCount()
	id, err := s.store.Record(gameName, result.WPM, seconds, meta)
	if err != nil {
		s.warn("typer: o recorde não foi gravado: " + err.Error())
		return false
	}
	s.lastID = id
	if s.isBestUnknown || s.hasBest && result.WPM <= s.best {
		return false
	}
	s.best, s.hasBest = result.WPM, true
	return true
}

func (s *Session) fits() bool {
	cols, rows := s.canvas.Size()
	return cols >= needCols && rows >= needRows
}
