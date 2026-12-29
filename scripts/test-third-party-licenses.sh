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
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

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
check "não trata o cli-kit como terceiro" test "$(grep -c '^github.com/hatus/' "$output")" -eq 0

# cache temporário, abastecido pelo da máquina, sem a licença de um módulo
toolchain=$(go env GOROOT)
proxy="file://$(go env GOMODCACHE)/cache/download,$(go env GOPROXY)"
module=github.com/gdamore/tcell/v3
(
  export PATH="$toolchain/bin:$PATH" GOTOOLCHAIN=local
  export GOMODCACHE="$work/mod" GOPROXY="$proxy" GOFLAGS=-modcacherw
  cd "$repo" && go mod download &&
    rm "$(go list -m -f '{{.Dir}}' "$module")/LICENSE" &&
    { bash "$script" >"$work/out" 2>"$work/err"; echo "$?" >"$work/rc"; }
)
check "licença ausente: o script roda até o fim" test -f "$work/rc"
check "licença ausente: falha" test "$(cat "$work/rc" 2>/dev/null)" = 1
check "licença ausente: nomeia o módulo" grep -q "$module .* não tem arquivo de licença" "$work/err"
check "licença ausente: não deixa arquivo" test ! -e "$output"

exit $fail
