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
	if len(args) > 1 {
		return a.fail(2, "uso: games scores [jogo]")
	}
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
	report, err := scoresReport(store, names)
	if err != nil {
		return a.fail(1, "%v", err)
	}
	a.out(report)
	return 0
}

// scoresReport é o texto do `games scores`: um bloco por jogo.
func scoresReport(store *score.Store, names []string) (string, error) {
	var out strings.Builder
	for i, name := range names {
		if i > 0 {
			out.WriteString("\n")
		}
		out.WriteString(printable(name) + "\n")
		top, err := store.Top(name, scoresShown)
		if err != nil {
			return "", err
		}
		if len(top) == 0 {
			out.WriteString("  nenhuma partida registrada\n")
		}
		for rank, entry := range top {
			fmt.Fprintf(&out, "  %2d. %6d  %s  %dm%02ds%s\n",
				rank+1, entry.Score, printable(score.LocalTime(entry.PlayedAt)), entry.DurationS/60, entry.DurationS%60, metaSuffix(entry.Meta))
		}
	}
	return out.String(), nil
}

// printable troca por espaço os caracteres de controle de um texto de fora: um
// valor do banco ou uma linha que cita um caminho.
func printable(text string) string { return controlChars.ReplaceAllString(text, " ") }

// metaSuffix é o que a partida guardou em meta e cabe no fim da linha do `games
// scores`: modo, precisão (acc), ppm bruto (raw) e palavras certas do total. O
// que o jogo não grava fica de fora.
func metaSuffix(meta string) string {
	var details struct {
		Mode       string `json:"mode"`
		Acc        int    `json:"acc"`
		Raw        int    `json:"raw"`
		WordsOK    int    `json:"words_ok"`
		WordsWrong int    `json:"words_wrong"`
	}
	if meta == "" || json.Unmarshal([]byte(meta), &details) != nil {
		return ""
	}
	var out strings.Builder
	if details.Mode != "" {
		out.WriteString("  " + printable(details.Mode))
	}
	if details.Acc > 0 {
		fmt.Fprintf(&out, "  %d%%", details.Acc)
	}
	if details.Raw > 0 {
		fmt.Fprintf(&out, "  bruto %d", details.Raw)
	}
	if total := details.WordsOK + details.WordsWrong; total > 0 {
		fmt.Fprintf(&out, "  %d/%d palavras", details.WordsOK, total)
	}
	return out.String()
}

// backup é o `games backup [arquivo]`.
func (a *app) backup(args []string) int {
	isOption := len(args) == 1 && strings.HasPrefix(args[0], "-")
	if len(args) > 1 || isOption {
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
	a.out("backup: " + printable(file) + "\n")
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
		a.out(printable(line) + "\n")
	}
	return 0
}
