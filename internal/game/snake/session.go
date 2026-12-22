package snake

import (
	"maps"
	"time"

	"github.com/hatus/cli-kit/canvas"
	"github.com/hatus/cli-kit/tui"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/loop"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/sound"
	"github.com/hatus/games-cli/internal/ui"
)

const (
	readOnly      = "Configuração só leitura."
	gameName      = "snake"
	topRows       = 10
	scoringFormat = 2 // meta.scoring: pontos pelo nível em que a fruta foi comida
)

// deps são as dependências que os testes trocam.
type deps struct {
	now  func() time.Time
	rand func(bound int) int
	beep func()
}

// soundPlayer é o som da partida (*sound.Player); os testes trocam por um que só
// anota.
type soundPlayer interface {
	Play(effect sound.Effect)
	SetEnabled(enabled bool)
	Finish(grace time.Duration)
}

// Session é uma partida de ponta a ponta: a cobrinha, as pausas, os modais, o
// fim de jogo e a gravação dos pontos. Não toca no terminal além do canvas, e só
// a goroutine do jogo a usa.
type Session struct {
	canvas canvas.Canvas
	cfg    config.Values // a da partida em curso
	next   config.Values // a salva pela pessoa, que a próxima partida usa
	save   func(config.Values) error
	dialog *settingsDialog // não nulo com o settingsModal
	store  *score.Store
	warn   func(string)
	rand   func(bound int) int
	sound  soundPlayer
	loop   *loop.Loop

	game *Game
	tick time.Duration // o intervalo atual do loop
	over *ui.Result    // não nulo depois de morrer ou vencer

	best          int
	hasBest       bool
	isBestUnknown bool          // a leitura do recorde falhou: nenhuma partida pode se dizer recorde
	top           []Top         // nil: recordes indisponíveis
	played        time.Duration // tempo jogado, em ticks

	modal        modal
	modalPause   loop.Reason // a pausa que havia antes do modal; NoReason se não havia
	isFocused    bool
	isRestarting bool // r no fim de jogo, e o terminal ainda não comporta outro tabuleiro
	isStarting   bool // contagem antes do primeiro passo: "Começa em", não "Retoma em"
}

func newSession(canvas canvas.Canvas, env game.Env, dependencies deps) *Session {
	cfg, warn := env.Config, env.Warn
	if warn == nil {
		warn = func(string) {}
	}
	session := &Session{
		canvas:     canvas,
		cfg:        cfg,
		next:       maps.Clone(cfg),
		save:       env.SaveConfig,
		store:      env.Store,
		warn:       warn,
		rand:       dependencies.rand,
		isFocused:  true,
		isStarting: true,
	}
	session.sound = sound.New(sound.Options{
		Enabled: cfg.Bool(soundKey), Dir: env.SoundDir, Beep: dependencies.beep, Warn: warn,
	})
	session.tick = tickFor(cfg.Int(speedStartKey))
	countdown := time.Duration(cfg.Int(config.ResumeSecondsKey)) * time.Second
	session.loop = loop.New(session.tick, countdown, dependencies.now)
	// começa já na contagem, para dar tempo de pôr a mão nas setas
	session.loop.Pause(loop.User)
	session.loop.Resume(loop.AnyReason)
	if !session.newGame() {
		session.loop.Pause(loop.Small)
	}
	session.checkSize()
	return session
}

// Timeout é quanto falta para o relógio mudar sozinho.
func (s *Session) Timeout() time.Duration { return s.loop.Timeout() }

// Update anda o relógio: um passo da cobrinha, se o tick venceu.
func (s *Session) Update() {
	if s.loop.Advance() {
		s.step()
	}
}

// Draw desenha o quadro inteiro.
func (s *Session) Draw() {
	if s.loop.State() == loop.Running {
		s.isStarting = false
	}
	s.canvas.Clear()
	if s.modal == settingsModal {
		s.drawSettings()
		return
	}
	switch {
	case s.over != nil && s.fits():
		area := drawGame(s.canvas, s.game, s.top)
		ui.GameOver(s.canvas, area, *s.over)
	case s.over != nil:
		ui.GameOver(s.canvas, tui.Area{}, *s.over)
	case !s.fits():
		cols, rows := Need(MinWidth, MinHeight)
		if s.game != nil {
			cols, rows = Need(s.game.width, s.game.height)
		}
		var extra []tui.Hint
		if tui.SettingsFits(s.canvas) {
			extra = []tui.Hint{{Key: "c", Label: "config"}}
		}
		tui.TooSmall(s.canvas, cols, rows, extra...)
	default:
		area := drawGame(s.canvas, s.game, s.top)
		s.drawOverlay(area)
	}
}

// Close espera os sons terminarem.
func (s *Session) Close() { s.sound.Finish(2 * time.Second) }

// newGame começa uma partida no tamanho da tela; false se o terminal não comporta
// nem o menor tabuleiro.
func (s *Session) newGame() bool {
	s.cfg = maps.Clone(s.next)
	cols, rows := s.canvas.Size()
	width, height, ok := BoardSize(s.cfg.Text(boardKey), rows, cols, autoWidthFrom(s.cfg))
	if !ok {
		return false
	}
	opts := optionsFrom(s.cfg, width, height)
	opts.Rand = s.rand
	s.game = New(opts)
	s.setTick()
	s.over = nil
	s.played = 0
	s.isStarting = true
	s.loadBest()
	s.top = s.loadTop()
	return true
}

// loadBest lê o recorde; se a leitura falha, avisa e deixa o recorde incerto.
func (s *Session) loadBest() {
	var err error
	s.best, s.hasBest, err = s.store.Best(gameName)
	s.isBestUnknown = err != nil
	if err != nil {
		s.warn(err.Error())
	}
}

// tickFor é o intervalo entre passos, a speed passos por segundo.
func tickFor(speed int) time.Duration { return time.Second / time.Duration(speed) }

func (s *Session) setTick() {
	s.tick = tickFor(s.game.Speed())
	s.loop.SetTick(s.tick)
}

// fits diz se o terminal comporta o tabuleiro atual.
func (s *Session) fits() bool {
	if s.game == nil {
		return false
	}
	needCols, needRows := Need(s.game.width, s.game.height)
	cols, rows := s.canvas.Size()
	return cols >= needCols && rows >= needRows
}

// checkSize pausa a partida quando o tabuleiro não cabe e retoma quando volta a caber.
func (s *Session) checkSize() {
	switch {
	case s.over != nil && !s.isRestarting:
		return
	case s.isRestarting:
		if s.startNewBoard() {
			s.isRestarting = false
		}
	case s.game == nil:
		if s.newGame() {
			s.loop.Resume(loop.Small)
		}
	case s.fits():
		s.loop.Resume(loop.Small)
	default:
		s.loop.Pause(loop.Small)
	}
}

// Resize avisa que o terminal mudou de tamanho.
func (s *Session) Resize() {
	if s.modal == noModal {
		s.checkSize()
	}
}

// startNewBoard começa uma partida e tira a pausa; pausa de novo se o terminal
// encolheu e o tabuleiro não cabe. False se não comporta nem o menor tabuleiro.
func (s *Session) startNewBoard() bool {
	if !s.newGame() {
		return false
	}
	s.loop.Resume(loop.AnyReason)
	if !s.fits() {
		s.loop.Pause(loop.Small)
	}
	return true
}

// restart começa outra partida depois do fim de jogo. Se a tela encolheu e já
// não comporta um tabuleiro, espera o terminal crescer.
func (s *Session) restart() {
	if s.startNewBoard() {
		return
	}
	s.isRestarting = true
	s.over = nil
	s.game = nil
	s.loop.Resume(loop.AnyReason)
	s.loop.Pause(loop.Small)
}

// step anda um passo da cobrinha.
func (s *Session) step() {
	if s.game == nil || s.over != nil {
		return
	}
	s.played += s.tick
	levelBefore := s.game.Level()
	result := s.game.Step()
	switch result {
	case Ate:
		s.sound.Play(s.eatEffect(levelBefore))
		s.setTick()
	case Died, Won:
		s.finish(result) // antes do som: é o finish que sabe se bateu o recorde
		s.sound.Play(s.endEffect(result))
		s.loop.Pause(loop.User) // para o tick; o fim de jogo tem as próprias teclas
	}
}

// eatEffect é o som da fruta comida: sobe de tom a cada fruta do nível, e a que
// muda o nível só toca o de nível.
func (s *Session) eatEffect(levelBefore int) sound.Effect {
	if s.game.Level() > levelBefore {
		return sound.LevelUp
	}
	return sound.Eat(s.game.FruitsInLevel())
}

// endEffect é o som do fim de jogo: o recorde vale mais que a vitória e a
// derrota. A vitória toca o tom mais alto da fruta.
func (s *Session) endEffect(result Result) sound.Effect {
	switch {
	case s.over.NewBest:
		return sound.Record
	case result == Won:
		return sound.Eat(sound.EatSteps)
	default:
		return sound.Died
	}
}
