package sound

import "os/exec"

// process é um som em andamento.
type process interface {
	Wait() error
	Terminate() error
}

type command struct{ *exec.Cmd }

func (c command) Terminate() error { return c.Process.Kill() }

// candidates são os programas que tocam um WAV em cada sistema, na ordem de
// preferência, com os argumentos que vêm antes do arquivo.
func candidates(goos string) [][]string {
	switch goos {
	case "darwin":
		return [][]string{{"/usr/bin/afplay"}}
	case "linux":
		return [][]string{{"pw-play"}, {"paplay"}, {"aplay", "-q"}}
	default:
		return nil
	}
}

// findPlayer é o comando do primeiro programa instalado; nil se não há nenhum.
func findPlayer(goos string, lookPath func(string) (string, error)) []string {
	for _, argv := range candidates(goos) {
		if path, err := lookPath(argv[0]); err == nil {
			return append([]string{path}, argv[1:]...)
		}
	}
	return nil
}

func startCommand(argv []string) (process, error) {
	cmd := exec.Command(argv[0], argv[1:]...) // sem saída: vai para /dev/null
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return command{cmd}, nil
}
