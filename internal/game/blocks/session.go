package blocks

import (
	"time"

	"github.com/hatus/cli-kit/canvas"

	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/sound"
	"github.com/hatus/games-cli/internal/ui"
)

const (
	gameName      = "blocks"
	scoringFormat = 1 // meta.scoring: muda se a conta dos pontos mudar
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
	Finish(grace time.Duration)
}

// modal é a caixa aberta por cima da partida.
type modal int

const (
	noModal modal = iota
	helpModal
	quitModal
)

// Session é uma partida de ponta a ponta: o tabuleiro, a peça na mão, os modais,
// o fim de jogo e a gravação dos pontos. O jogo é por turnos: o relógio só mede a
// duração. Só a goroutine do jogo a usa.
type Session struct {
	canvas canvas.Canvas
	cfg    config.Values
	store  *score.Store
	warn   func(string)
	now    func() time.Time
	rand   func(bound int) int
	sound  soundPlayer

	game   *Game
	slot   int        // a peça escolhida
	cursor Point      // a origem da peça escolhida no tabuleiro
	over   *ui.Result // não nulo no fim de jogo
	modal  modal

	best          int  // 0 se não há partidas
	isBestUnknown bool // a leitura do recorde falhou: nenhuma partida pode se dizer recorde

	played     time.Duration // tempo jogado até countedAt
	countedAt  time.Time
	isCounting bool // o tempo desde countedAt é de jogo
	isFocused  bool
}

func newSession(canvas canvas.Canvas, env game.Env, dependencies deps) *Session {
	warn := env.Warn
	if warn == nil {
		warn = func(string) {}
	}
	session := &Session{
		canvas:    canvas,
		cfg:       env.Config,
		store:     env.Store,
		warn:      warn,
		now:       dependencies.now,
		rand:      dependencies.rand,
		isFocused: true,
	}
	session.sound = sound.New(sound.Options{
		Enabled: env.Config.Bool(soundKey), Dir: env.SoundDir, Beep: dependencies.beep, Warn: warn,
	})
	session.newGame()
	return session
}

// Timeout é longo porque nada muda sozinho na tela.
func (s *Session) Timeout() time.Duration { return time.Hour }

// Update não faz nada: o jogo só anda com as teclas.
func (s *Session) Update() {}

// Resize para ou retoma a contagem do tempo, conforme o tabuleiro cabe. O layout é
// escolhido a cada desenho.
func (s *Session) Resize() { s.updateClock() }

// Close espera os sons terminarem.
func (s *Session) Close() { s.sound.Finish(2 * time.Second) }

// newGame começa outra partida.
func (s *Session) newGame() {
	s.game = New(Options{Rand: s.rand})
	s.over = nil
	s.slot = 0
	s.cursor = Point{X: Side/2 - 1, Y: Side/2 - 1}
	s.keepInside()
	s.loadBest()
	s.played = 0
	s.isCounting = false
	s.updateClock()
}

// fits diz se o terminal comporta algum layout.
func (s *Session) fits() bool {
	_, ok := layoutFor(s.canvas.Size())
	return ok
}

// updateClock soma o tempo jogado até agora e decide se o que vem conta: sem foco,
// com um modal aberto, sem espaço na tela ou no fim de jogo, não.
func (s *Session) updateClock() {
	now := s.now()
	if s.isCounting {
		s.played += now.Sub(s.countedAt)
	}
	s.countedAt = now
	hasFocus := s.isFocused || !s.cfg.Bool(config.PauseOnFocusOutKey)
	s.isCounting = hasFocus && s.modal == noModal && s.over == nil && s.fits()
}

// selectPiece põe na mão a peça da posição slot, se ela ainda não foi usada.
func (s *Session) selectPiece(slot int) {
	if slot < 0 || slot >= TraySize || s.game.tray[slot].IsUsed() {
		return
	}
	s.slot = slot
	s.keepInside()
}

// move anda com a peça, sem sair do tabuleiro.
func (s *Session) move(step Point) {
	s.cursor.X += step.X
	s.cursor.Y += step.Y
	s.keepInside()
}

// keepInside puxa a peça escolhida para dentro do tabuleiro.
func (s *Session) keepInside() {
	piece := s.game.tray[s.slot]
	s.cursor.X = min(max(s.cursor.X, 0), Side-piece.Width)
	s.cursor.Y = min(max(s.cursor.Y, 0), Side-piece.Height)
}

// drop solta a peça escolhida; onde ela não cabe, não faz nada.
func (s *Session) drop() {
	cleared, ok := s.game.Place(s.slot, s.cursor)
	if !ok {
		return
	}
	s.sound.Play(sound.Snap)
	if s.game.IsOver() {
		s.finish()
		return
	}
	if cleared > 0 {
		s.sound.Play(sound.Eat(s.game.Streak()))
	}
	s.selectNext()
}

// selectNext escolhe a próxima peça disponível, dando a volta. Numa rodada nova,
// começa pela primeira.
func (s *Session) selectNext() {
	if !s.game.tray[s.slot].IsUsed() { // as peças acabaram e vieram outras
		s.selectPiece(0)
		return
	}
	for step := 1; step < TraySize; step++ {
		next := (s.slot + step) % TraySize
		if !s.game.tray[next].IsUsed() {
			s.selectPiece(next)
			return
		}
	}
}
