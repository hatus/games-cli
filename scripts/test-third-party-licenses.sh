#!/usr/bin/env bash
# Testa o third-party-licenses.sh: a saída não muda de uma execução para outra,
# não cita caminhos da máquina, e a falta de uma licença faz o script falhar.
# O último caso usa um cache de módulos temporário: o da máquina não é tocado.
#
# Uso: scripts/test-third-party-licenses.sh   (precisa de go e de rede ou dos
# módulos baixados)
set -u
export GOWORK="${GOWORK:-off}"

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
script="$repo/scripts/third-party-licenses.sh"
output="$repo/THIRD_PARTY_LICENSES"
# Nada é copiado, removido ou alterado antes de o diretório temporário estar
# criado e conferido: caminho absoluto, do usuário e vazio.
die() {
  printf 'test-third-party-licenses: %s\n' "$*" >&2
  exit 1
}
tmp=$(mktemp -d) || die "o mktemp -d não criou o diretório temporário"
if ! { [[ "$tmp" == /* && -d "$tmp" && ! -L "$tmp" && -O "$tmp" ]] &&
  contents=$(ls -A "$tmp") && [[ -z "$contents" ]] &&
  work=$(cd "$tmp" && pwd -P); }; then
  die "caminho temporário inválido: '$tmp'"
fi
trap 'rm -rf "${work:?}"' EXIT

fail=0
check() { # check <descrição> <comando de teste...>
  local desc=$1
  shift
  if "$@"; then
    printf 'ok    %s\n' "$desc"
  else
    printf 'FALHA %s\n' "$desc"
    fail=1
  fi
}

check "gera o arquivo" bash "$script"
cp "$output" "$work/first"
bash "$script" >/dev/null
check "duas execuções: mesma saída" cmp -s "$work/first" "$output"
check "não cita o HOME" test "$(grep -cF "$HOME/" "$output")" -eq 0
check "não cita o cache de módulos" test "$(grep -cF "$(go env GOMODCACHE)" "$output")" -eq 0
check "cita o Go" grep -q "^Go go[0-9.]*: LICENSE$" "$output"
check "cita o tcell" grep -q "^github.com/gdamore/tcell/v3 v[0-9.]*: LICENSE$" "$output"
check "não trata o go-libs como terceiro" test "$(grep -c '^github.com/hatus/' "$output")" -eq 0

# cache temporário, abastecido pelo da máquina, sem a licença de um módulo
toolchain=$(go env GOROOT)
proxy="file://$(go env GOMODCACHE)/cache/download,$(go env GOPROXY)"
module=github.com/gdamore/tcell/v3

# sem_licenca <descrição> <comando>: aplica o comando ao LICENSE do módulo, no
# cache temporário, e confere que o script falha.
sem_licenca() {
  local desc=$1 change=$2
  rm -f "${work:?}/rc" "${work:?}/err"
  chmod -R u+w "${work:?}/mod" 2>/dev/null
  rm -rf "${work:?}/mod"
  (
    export PATH="$toolchain/bin:$PATH" GOTOOLCHAIN=local
    export GOMODCACHE="$work/mod" GOPROXY="$proxy" GOFLAGS=-modcacherw
    cd "$repo" && go mod download &&
      dir=$(go list -m -f '{{.Dir}}' "$module") &&
      # só altera a cópia do módulo no cache temporário; com um dir vazio, o
      # cd ficaria no repositório
      [[ "$dir" == "$work/mod/"* ]] && cd "$dir" && eval "$change" &&
      { bash "$script" >"$work/out" 2>"$work/err"; echo "$?" >"$work/rc"; }
  )
  check "$desc: o script roda até o fim" test -f "$work/rc"
  check "$desc: falha" test "$(cat "$work/rc" 2>/dev/null)" = 1
  check "$desc: nomeia o módulo" grep -q "$module .* não tem arquivo de licença" "$work/err"
  check "$desc: não deixa arquivo" test ! -e "$output"
}

sem_licenca "licença ausente" "rm LICENSE"
# um aviso de terceiros não substitui a licença do próprio módulo
sem_licenca "só avisos de terceiros" "mv LICENSE LICENSE-3RD-PARTY"

exit $fail
