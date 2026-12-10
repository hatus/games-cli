package snake

import (
	"maps"
	"regexp"
	"time"

	"github.com/hatus/games-cli/internal/canvas"
	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/game"
	"github.com/hatus/games-cli/internal/input"
	"github.com/hatus/games-cli/internal/loop"
	"github.com/hatus/games-cli/internal/score"
	"github.com/hatus/games-cli/internal/ui"
)

const (
	readOnly      = "Configuração só leitura."
	gameName      = "snake"
	topRows       = 10
	scoringFormat = 2 // meta.scoring: pontos pelo nível em que a fruta foi comida
)

// shortYear tira o século do ano: "15/01/2026 16:20" vira "15/01/26 16:20".
var shortYear = regexp.MustCompile(`^(\d\d/\d\d/)\d\d(\d\d \d\d:\d\d)$`)

// modal é a caixa aberta por cima da partida.
type modal int

const (
	noModal modal = iota
	helpModal
	quitModal
	settingsModal
)

// deps são as dependências que os testes trocam.
type deps struct {
	now  func() time.Time
	rand func(n int) int
	beep func()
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
	rand   func(n int) int
	sound  *Sound
	loop   *loop.Loop

	game *Game
	tick time.Duration // o intervalo atual do loop
	over *ui.Result    // não nulo depois de morrer ou vencer

	best    int
	hasBest bool
	top     []Top         // nil: recordes indisponíveis
	played  time.Duration // tempo jogado, em ticks

	modal      modal
	modalPause loop.Reason // a pausa que havia antes do modal; NoReason se não havia
	focused    bool
	restarting bool // r no fim de jogo, e o terminal ainda não comporta outro tabuleiro
	starting   bool // contagem antes do primeiro passo: "Começa em", não "Retoma em"
}

func newSession(c canvas.Canvas, env game.Env, d deps) *Session {
	cfg, warn := env.Config, env.Warn
	if warn == nil {
		warn = func(string) {}
	}
	s := &Session{
		canvas:   c,
		cfg:      cfg,
		next:     maps.Clone(cfg),
		save:     env.SaveConfig,
		store:    env.Store,
		warn:     warn,
		rand:     d.rand,
		sound:    newSound(cfg.Bool("sound"), d.beep, warn),
		focused:  true,
		starting: true,
	}
	s.tick = tickFor(cfg.Int("speed.start"))
	countdown := time.Duration(cfg.Int("resume_seconds")) * time.Second
	s.loop = loop.New(s.tick, countdown, d.now)
	// começa já na contagem, para dar tempo de pôr a mão nas setas
	s.loop.Pause(loop.User)
	s.loop.Resume(loop.AnyReason)
	if !s.newGame() {
		s.loop.Pause(loop.Small)
	}
	s.checkSize()
	return s
}

// Timeout é quanto falta para o relógio mudar sozinho.
func (s *Session) Timeout() time.Duration { return s.loop.Timeout() }

// Update anda o relógio: um passo da cobrinha, se o tick venceu.
func (s *Session) Update() {
	if s.loop.Advance() {
		s.step()
	}
}

// Close espera os sons terminarem.
func (s *Session) Close() { s.sound.Finish(2 * time.Second) }

// newGame começa uma partida no tamanho da tela; false se o terminal não comporta
// nem o menor tabuleiro.
func (s *Session) newGame() bool {
	s.cfg = maps.Clone(s.next)
	cols, rows := s.canvas.Size()
	width, height, ok := BoardSize(s.cfg.Text("board"), rows, cols, autoWidthFrom(s.cfg))
	if !ok {
		return false
	}
	opts := optionsFrom(s.cfg, width, height)
	opts.Rand = s.rand
	s.game = New(opts)
	s.setTick()
	s.over = nil
	s.played = 0
	s.starting = true
	s.best, s.hasBest = s.store.Best(gameName)
	s.top = s.loadTop()
	return true
}

// tickFor é o intervalo entre passos, a speed passos por segundo.
func tickFor(speed int) time.Duration { return time.Second / time.Duration(speed) }

func (s *Session) setTick() {
	s.tick = tickFor(s.game.Speed())
	s.loop.SetTick(s.tick)
}

// loadTop lê o ranking; nil se não há banco ou se a leitura falha.
func (s *Session) loadTop() []Top {
	if s.store == nil {
		return nil
	}
	entries, err := s.store.Top(gameName, topRows)
	if err != nil {
		s.warn(err.Error())
		return nil
	}
	top := make([]Top, len(entries))
	for i, e := range entries {
		top[i] = Top{Score: e.Score, Date: shortYear.ReplaceAllString(score.LocalTime(e.PlayedAt), "${1}${2}")}
	}
	return top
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
	case s.over != nil && !s.restarting:
		return
	case s.restarting:
		if s.newGame() {
			s.restarting = false
			s.loop.Resume(loop.AnyReason)
			if !s.fits() {
				s.loop.Pause(loop.Small)
			}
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

// record grava a partida; extra entra no meta. False se a gravação falhou.
func (s *Session) record(extra map[string]any) bool {
	wrap := 0
	if s.cfg.Bool("wrap_walls") {
		wrap = 1
	}
	meta := map[string]any{
		"scoring": scoringFormat, "level": s.game.Level(), "fruits": s.game.Fruits(),
		"width": s.game.Width(), "height": s.game.Height(), "wrap": wrap,
	}
	for k, v := range extra {
		meta[k] = v
	}
	seconds := int((s.played + time.Second/2) / time.Second)
	if _, err := s.store.Record(gameName, s.game.Score(), seconds, meta); err != nil {
		s.warn(err.Error())
		return false
	}
	return true
}

// finish encerra a partida e guarda o resultado para a tela de fim de jogo.
func (s *Session) finish(result Result) {
	over := ui.Result{Score: s.game.Score(), Won: result == Won, Config: true}
	if s.store != nil {
		recorded := s.record(nil)
		over.NewBest = recorded && over.Score > 0 && (!s.hasBest || over.Score > s.best)
		s.top = s.loadTop()
	}
	s.over = &over
}

// leave sai da partida; os pontos já feitos ficam gravados como abandonados.
func (s *Session) leave() {
	if s.store != nil && s.game != nil && s.over == nil && s.game.Score() > 0 {
		s.record(map[string]any{"abandoned": 1})
	}
}

// openModal pausa a partida; trocar de modal preserva a pausa que havia antes.
func (s *Session) openModal(m modal) {
	if s.modal == noModal {
		s.modalPause = loop.NoReason
		if s.loop.State() == loop.Paused {
			s.modalPause = s.loop.Reason()
		}
		if s.modalPause == loop.Focus {
			s.focused = false
		}
		s.loop.Pause(loop.User)
	}
	s.modal = m
}

func (s *Session) closeModal() {
	s.modal = noModal
	s.dialog = nil
	s.loop.Resume(loop.AnyReason)
	switch {
	case s.modalPause == loop.User:
		s.loop.Pause(loop.User)
	case !s.fits():
		s.loop.Pause(loop.Small)
	case !s.focused && s.cfg.Bool("pause_on_focus_out"):
		s.loop.Pause(loop.Focus)
	}
	// o terminal pode ter crescido com o diálogo aberto, e ainda não há tabuleiro
	if s.game == nil {
		s.checkSize()
	}
}

// openSettings abre o diálogo com a config que a próxima partida vai usar.
func (s *Session) openSettings() {
	if !ui.SettingsFits(s.canvas) {
		return
	}
	width, height := MinWidth, MinHeight
	if s.game != nil {
		width, height = s.game.width, s.game.height
	}
	s.dialog = newSettingsDialog(s.next, width, height)
	if s.save == nil {
		s.dialog.Error = readOnly
	}
	s.openModal(settingsModal)
}

// settingsEvent trata uma tecla com o diálogo de configurações aberto.
func (s *Session) settingsEvent(ev input.Event) {
	// escondido (terminal pequeno demais), só dá para fechar
	if !ui.SettingsFits(s.canvas) && ev.Kind != input.Esc && ev.Kind != input.Quit {
		return
	}
	switch s.dialog.Key(ev) {
	case ui.SettingsCancel:
		s.closeModal()
	case ui.SettingsSave:
		s.saveSettings()
	}
}

// saveSettings grava o que mudou. O som vale na hora; o resto, na próxima partida.
// Se a gravação falha, o diálogo continua aberto.
func (s *Session) saveSettings() {
	changes := s.dialog.changes()
	if len(changes) == 0 {
		s.closeModal()
		return
	}
	if s.save == nil {
		s.dialog.Error = readOnly
		return
	}
	if err := s.save(changes); err != nil {
		s.dialog.Error = "Não salvou: " + config.SaveReason(err) + "."
		s.warn(err.Error())
		return
	}
	next := maps.Clone(s.next)
	maps.Copy(next, changes)
	s.next = next
	if on, ok := changes["sound"].(bool); ok {
		s.sound.SetEnabled(on)
	}
	// partida que nem começou e não cabe na tela: refaz já, senão um tabuleiro
	// grande demais deixaria a pessoa presa no aviso de terminal pequeno
	if s.over == nil && s.played == 0 && !s.fits() && !s.newGame() {
		s.game = nil
	}
	s.closeModal()
}

// modalEvent trata uma tecla com um modal aberto; true para sair.
func (s *Session) modalEvent(ev input.Event) (quit bool) {
	if s.modal == helpModal {
		if ev.Kind == input.Help || ev.Kind == input.Esc {
			s.closeModal()
		}
		return false
	}
	if ev.Kind == input.Enter && s.fits() {
		s.leave()
		return true
	}
	if ev.Kind == input.Esc || ev.Kind == input.PauseToggle {
		s.closeModal()
	}
	return false
}

var directions = map[input.Kind]Direction{
	input.Up: Up, input.Down: Down, input.Left: Left, input.Right: Right,
}

// HandleEvent trata um evento do teclado ou do foco; true para sair do jogo.
func (s *Session) HandleEvent(ev input.Event) (quit bool) {
	if s.modal == settingsModal {
		// antes do q genérico: no diálogo ele só descarta as mudanças
		switch ev.Kind {
		case input.EOF, input.Interrupt, input.FocusIn, input.FocusOut:
		default:
			s.settingsEvent(ev)
			return false
		}
	}
	switch ev.Kind {
	case input.EOF:
		return true // o terminal sumiu: não há o que gravar
	case input.Interrupt:
		s.leave()
		return true
	case input.Quit:
		// sem partida à vista (fim de jogo, terminal pequeno) não há o que confirmar
		if s.over != nil || !s.fits() {
			s.leave()
			return true
		}
		if s.modal != quitModal {
			s.openModal(quitModal)
		}
		return false
	case input.FocusIn, input.FocusOut:
		s.focused = ev.Kind == input.FocusIn
		if s.modal != noModal {
			return false
		}
	}
	if s.modal != noModal {
		return s.modalEvent(ev)
	}
	s.boardEvent(ev)
	return false
}

// boardEvent trata uma tecla ou um evento de foco sem modal aberto: abrir a
// ajuda, recomeçar, pausar, retomar ou virar a cobrinha.
func (s *Session) boardEvent(ev input.Event) {
	if ev.Kind == input.Settings {
		s.openSettings()
		return
	}
	if ev.Kind == input.Help && s.over == nil && s.fits() {
		s.openModal(helpModal)
		return
	}
	if s.over != nil {
		if ev.Kind == input.Restart {
			s.restart()
		}
		return
	}
	if ev.Kind == input.FocusIn || ev.Kind == input.FocusOut {
		if s.cfg.Bool("pause_on_focus_out") {
			s.loop.Handle(ev.Kind)
		}
		return
	}
	if s.loop.Handle(ev.Kind) {
		// p/espaço com o tabuleiro sem caber: vira pausa Small, que retoma sozinha no resize
		if s.loop.State() == loop.Resuming && !s.fits() {
			s.loop.Pause(loop.Small)
		}
		return
	}
	if d, ok := directions[ev.Kind]; ok && s.game != nil && s.loop.State() != loop.Paused {
		s.game.Turn(d)
	}
}

// restart começa outra partida depois do fim de jogo. Se a tela encolheu e já
// não comporta um tabuleiro, espera o terminal crescer.
func (s *Session) restart() {
	if s.newGame() {
		s.loop.Resume(loop.AnyReason)
		if !s.fits() {
			s.loop.Pause(loop.Small)
		}
		return
	}
	s.restarting = true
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
	result := s.game.Step()
	switch result {
	case Ate:
		s.sound.Play(CueAte)
		s.setTick()
	case Won:
		s.sound.Play(CueWon)
	case Died:
		s.sound.Play(CueDied)
	}
	if result == Died || result == Won {
		s.finish(result)
		s.loop.Pause(loop.User) // para o tick; o fim de jogo tem as próprias teclas
	}
}

// Draw desenha o quadro inteiro.
func (s *Session) Draw() {
	if s.loop.State() == loop.Running {
		s.starting = false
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
		ui.GameOver(s.canvas, ui.Area{}, *s.over)
	case !s.fits():
		cols, rows := Need(MinWidth, MinHeight)
		if s.game != nil {
			cols, rows = Need(s.game.width, s.game.height)
		}
		var extra [][2]string
		if ui.SettingsFits(s.canvas) {
			extra = [][2]string{{"c", "config"}}
		}
		ui.Small(s.canvas, cols, rows, extra...)
	default:
		area := drawGame(s.canvas, s.game, s.top)
		s.drawOverlay(area)
	}
}

// drawSettings desenha o diálogo de configurações, ou o aviso se ele não couber.
func (s *Session) drawSettings() {
	if ui.SettingsFits(s.canvas) {
		ui.SettingsBox(s.canvas, &s.dialog.Settings)
		return
	}
	cols, rows := ui.SettingsNeed()
	ui.Small(s.canvas, cols, rows)
}

// drawOverlay desenha a caixa que cobre a partida: modal, pausa ou contagem.
func (s *Session) drawOverlay(area ui.Area) {
	switch {
	case s.modal == helpModal:
		ui.HelpBox(s.canvas, area)
	case s.modal == quitModal:
		ui.QuitBox(s.canvas, area, s.game.Score(), s.store != nil)
	case s.loop.State() == loop.Paused:
		ui.PauseBox(s.canvas, area, s.loop.Reason() == loop.Focus)
	case s.loop.State() == loop.Resuming:
		ui.CountdownBox(s.canvas, area, s.loop.Countdown(), s.starting)
	}
}
