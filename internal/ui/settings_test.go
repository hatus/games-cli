package ui

import (
	"testing"

	"github.com/hatus/games-cli/internal/input"
)

func sample() *Settings {
	return &Settings{
		Rows: []SettingRow{
			{Key: "on", Label: "Som", Kind: ToggleKind, Hint: "dica do som"},
			{Key: "n", Label: "Velocidade inicial", Short: "Vel.", Kind: RangeKind, Min: 1, Max: 60},
			{Key: "mode", Label: "Tabuleiro", Kind: ChoiceKind, Options: []string{"auto", "fixo"}},
		},
		Values: map[string]any{"on": true, "n": 8, "mode": "auto"},
	}
}

func keys(s *Settings, kinds ...input.Kind) (last SettingsResult) {
	for _, k := range kinds {
		last = s.Key(input.Event{Kind: k})
	}
	return last
}

func TestSettingsKeys(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kinds []input.Kind
		key   string
		want  any
	}{
		{"espaço alterna", []input.Kind{input.PauseToggle}, "on", false},
		{"seta alterna", []input.Kind{input.Right, input.Left}, "on", true},
		{"soma um", []input.Kind{input.Down, input.Right}, "n", 9},
		{"trava no mínimo", []input.Kind{input.Down, input.PageDown}, "n", 1},
		{"soma dez", []input.Kind{input.Down, input.PageUp}, "n", 18},
		{"fim vai ao máximo", []input.Kind{input.Down, input.End, input.Right}, "n", 60},
		{"início vai ao mínimo", []input.Kind{input.Down, input.Home}, "n", 1},
		{"espaço não mexe na barra", []input.Kind{input.Down, input.PauseToggle}, "n", 8},
		{"opção dá a volta", []input.Kind{input.Up, input.Left}, "mode", "fixo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := sample()
			keys(s, tc.kinds...)
			if got := s.Values[tc.key]; got != tc.want {
				t.Errorf("%s = %v, esperava %v", tc.key, got, tc.want)
			}
		})
	}
	s := sample()
	if keys(s, input.Enter) != SettingsSave || keys(s, input.Esc) != SettingsCancel || keys(s, input.Quit) != SettingsCancel {
		t.Error("Enter salva; Esc e q cancelam")
	}
}

func TestSettingsBox(t *testing.T) {
	target := newCanvas(t, 80, 24)
	s := sample()
	s.Note = "* aviso"
	SettingsBox(target, s)
	match(t, target, `Configurações[\s\S]*▸ Som +\[x\][\s\S]*Velocidade inicial ◂━─+ +8 ▸[\s\S]*‹ auto ›`, "linhas")
	match(t, target, `dica do som[\s\S]*\* aviso[\s\S]*<space>/p marca[\s\S]*Enter salvar`, "rodapé")
	noEllipsis(t, target, "diálogo largo")

	for _, label := range []string{"A", "B", "C", "D"} {
		s.Rows = append(s.Rows, SettingRow{Key: label, Label: label, Kind: ToggleKind})
	}
	small := newCanvas(t, 22, 8)
	SettingsBox(small, s)
	match(t, small, `▸ Som[\s\S]*Enter ok  Esc/q sai`, "menor tela")
	keys(s, input.Up)
	small.Clear()
	SettingsBox(small, s)
	match(t, small, `▸ D`, "a rolagem segue o cursor")
	match(t, small, `▲`, "há itens acima")
	keys(s, input.Up, input.Up, input.Up, input.Up)
	small.Clear()
	SettingsBox(small, s)
	match(t, small, `▸ Tabuleiro +‹ auto ›`, "o cursor sobe")
	match(t, small, `▼`, "há itens abaixo")
	keys(s, input.Up)
	small.Clear()
	SettingsBox(small, s)
	match(t, small, `▸ Vel\. +‹ +8 ›`, "rótulo e barra curtos")
}
