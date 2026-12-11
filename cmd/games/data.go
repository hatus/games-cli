package main

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/hatus/games-cli/internal/backup"
	"github.com/hatus/games-cli/internal/config"
	"github.com/hatus/games-cli/internal/score"
)

const scoresShown = 10

// scores é o `games scores [jogo]`: o top 10 de cada jogo, ou de um só.
func (a *app) scores(args []string) int {
	var names []string
	if len(args) == 1 {
		if _, ok := a.games.find(args[0]); !ok {
			return a.unknownGame(args[0])
		}
		names = args
	}
	store, err := score.Open(score.DefaultPath())
	if err != nil {
		return a.fail(1, "%v", err)
	}
	defer func() { _ = store.Close() }()
	if names == nil {
		if names, err = store.Games(); err != nil {
			return a.fail(1, "%v", err)
		}
	}
	if len(names) == 0 {
		a.out("nenhuma partida registrada\n")
		return 0
	}
	var out strings.Builder
	for i, name := range names {
		if i > 0 {
			out.WriteString("\n")
		}
		out.WriteString(name + "\n")
		top, err := store.Top(name, scoresShown)
		if err != nil {
			return a.fail(1, "%v", err)
		}
		if len(top) == 0 {
			out.WriteString("  nenhuma partida registrada\n")
		}
		for rank, e := range top {
			fmt.Fprintf(&out, "  %2d. %6d  %s  %dm%02ds%s\n",
				rank+1, e.Score, score.LocalTime(e.PlayedAt), e.DurationS/60, e.DurationS%60, metaSuffix(e.Meta))
		}
	}
	a.out(out.String())
	return 0
}

// metaSuffix é o que a partida guardou em meta e cabe no fim da linha do `games
// scores`: modo, precisão (acc), ppm bruto (raw) e palavras certas do total. O
// que o jogo não grava fica de fora.
func metaSuffix(meta string) string {
	var m struct {
		Mode       string `json:"mode"`
		Acc        int    `json:"acc"`
		Raw        int    `json:"raw"`
		WordsOK    int    `json:"words_ok"`
		WordsWrong int    `json:"words_wrong"`
	}
	if meta == "" || json.Unmarshal([]byte(meta), &m) != nil {
		return ""
	}
	var out strings.Builder
	if m.Mode != "" {
		out.WriteString("  " + controlChars.ReplaceAllString(m.Mode, " "))
	}
	if m.Acc > 0 {
		fmt.Fprintf(&out, "  %d%%", m.Acc)
	}
	if m.Raw > 0 {
		fmt.Fprintf(&out, "  bruto %d", m.Raw)
	}
	if total := m.WordsOK + m.WordsWrong; total > 0 {
		fmt.Fprintf(&out, "  %d/%d palavras", m.WordsOK, total)
	}
	return out.String()
}

// backup é o `games backup [arquivo]`.
func (a *app) backup(args []string) int {
	if len(args) > 1 || len(args) == 1 && strings.HasPrefix(args[0], "-") {
		return a.fail(2, "uso: games backup [arquivo]")
	}
	opts := backup.Options{Conf: config.Dir()}
	if len(args) == 1 {
		opts.File = args[0]
	}
	file, err := backup.Create(a.ctx, opts)
	if err != nil {
		return a.fail(1, "%v", err)
	}
	a.out("backup: " + file + "\n")
	return 0
}

// restore é o `games restore <arquivo> [--merge] [--force]`.
func (a *app) restore(args []string) int {
	opts := backup.Options{Conf: config.Dir()}
	var files []string
	for _, arg := range args {
		switch {
		case arg == "--merge":
			opts.Merge = true
		case arg == "--force":
			opts.Force = true
		case strings.HasPrefix(arg, "-"):
			return a.fail(2, "opção desconhecida: %s\n%s", arg, help)
		default:
			files = append(files, arg)
		}
	}
	if len(files) != 1 {
		return a.fail(2, "uso: games restore <arquivo> [--merge] [--force]")
	}
	opts.File = files[0]
	report, err := backup.Restore(a.ctx, opts)
	if err != nil {
		return a.fail(1, "%v", err)
	}
	for _, line := range report {
		a.out(line + "\n")
	}
	return 0
}
