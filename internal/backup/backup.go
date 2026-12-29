// Package backup é o `games backup` e o `games restore`, para trocar de máquina.
//
// O arquivo é um .tar.gz com manifest.json (formato, created_at, user_version),
// scores.db (cópia consistente, por VACUUM INTO) e conf/*.yaml.
//
// O restore recusa qualquer entrada fora dessa lista, ou que não seja arquivo
// comum ou diretório, o que cobre caminho absoluto, `..` e symlink. Depois
// confere o integrity_check e o user_version: recusa um backup de versão mais
// nova e migra um mais antigo. A tabela scores precisa ser uma tabela comum, só
// com as colunas do games-cli. As partidas são copiadas para um banco novo, e é
// dele que o restore lê: nada mais do arquivo recebido chega ao banco atual.
//
// Arquivos novos com dados da pessoa (backup, .bak, banco e .yaml) são criados
// com modo 0600. Nenhum arquivo que já existia é reaproveitado para isso: um
// .bak, .bak-wal ou .bak-journal ocupado leva a outro sufixo, e os temporários ficam num
// diretório novo.
//
// O banco atual é copiado para scores.db.bak-<ts> e recebe as partidas do backup
// no mesmo arquivo, numa transação: uma partida aberta em outro terminal
// continua valendo. Sem banco, o SQLite cria um, que recebe as partidas do
// mesmo jeito, sem .bak. Com banco ilegível, a troca é um rename no mesmo
// diretório.
// Com Merge as partidas se somam às atuais. Os .yaml só são restaurados onde não
// existem, ou com Force, que antes salva um .bak.
//
// Cancelar o contexto interrompe a operação e apaga os temporários. Depois do
// passo que não se desfaz no restore (mexer no banco) o cancelamento é
// ignorado, para o relatório dizer onde ficou o .bak.
package backup

import (
	"context"
	"errors"
	"regexp"

	"github.com/hatus/games-cli/internal/score"
)

const (
	format   = 1
	app      = "games-cli"
	manifest = "manifest.json"
	database = "scores.db"
	// canonical é o banco, no temporário do restore, para onde as partidas do
	// backup são copiadas
	canonical = "canonical.db"
	confDir   = "conf"
	columns   = "game, score, played_at, duration_s, meta" // as de scores, sem o id
)

var (
	yamlName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.yaml$`)

	errInterrupted = errors.New("interrompido")
)

// Options é o que o backup e o restore precisam saber.
type Options struct {
	Conf  string // diretório da config; vazio, o Create não leva .yaml e o Restore falha se o backup tiver algum
	DB    string // caminho do banco; vazio é score.DefaultPath()
	File  string // o .tar.gz; vazio, só no Create, gera um nome com a data
	Merge bool   // só no Restore: soma as partidas às atuais
	Force bool   // só no Restore: sobrescreve .yaml existentes

	onNoReturn func()                                  // testes: chamado no começo do passo que não se desfaz
	open       func(path string) (*score.Store, error) // testes: no lugar de score.Open ao abrir o banco atual no restore
}

// openCurrent abre o banco atual do restore.
func (o Options) openCurrent(path string) (*score.Store, error) {
	if o.open != nil {
		return o.open(path)
	}
	return score.Open(path)
}

func (o Options) dbPath() string {
	if o.DB != "" {
		return o.DB
	}
	return score.DefaultPath()
}

// noReturn devolve o contexto do passo que não se desfaz, imune a cancelamento.
func (o Options) noReturn(ctx context.Context) (context.Context, error) {
	if ctx.Err() != nil {
		return nil, errInterrupted
	}
	if o.onNoReturn != nil {
		o.onNoReturn()
	}
	return context.WithoutCancel(ctx), nil
}

// interrupted troca um erro causado pelo cancelamento por "interrompido". Só
// serve antes do passo que não se desfaz.
func interrupted(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return errInterrupted
	}
	return err
}
