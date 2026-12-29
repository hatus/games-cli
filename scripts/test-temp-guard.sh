#!/usr/bin/env bash
# Prova que o test-install.sh e o test-third-party-licenses.sh param, sem copiar,
# remover ou alterar nada, quando o mktemp -d falha ou devolve um caminho que não
# serve. Roda cópias deles num repositório falso, com um PATH só de dublês: os
# que alterariam arquivos ou chamariam outro programa apenas anotam a chamada.
#
# Uso: scripts/test-temp-guard.sh
set -u
unset BASH_ENV

die() {
  printf 'test-temp-guard: %s\n' "$*" >&2
  exit 1
}

# dublê não intercepta redirecionamento: com a raiz gravável, um script sem a
# guarda escreveria em caminhos como /out
if [[ -w / ]]; then
  echo "test-temp-guard: pulado, a raiz do sistema é gravável"
  exit 0
fi

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || die "não achei o repositório"

tmp=$(mktemp -d) || die "o mktemp -d não criou o diretório temporário"
if ! { [[ "$tmp" == /* && -d "$tmp" && ! -L "$tmp" && -O "$tmp" ]] &&
  contents=$(ls -A "$tmp") && [[ -z "$contents" ]] &&
  sandbox=$(cd "$tmp" && pwd -P); }; then
  die "caminho temporário inválido: '$tmp'"
fi
trap 'rm -rf "${sandbox:?}"' EXIT

stubs="$sandbox/bin"
log="$sandbox/ops.log"
mkdir -p "$stubs" "$sandbox/repo/scripts" "$sandbox/cwd/relativo" \
  "$sandbox/sentinela" "$sandbox/vazio" || die "não montei o ambiente"
echo "intacto" >"$sandbox/sentinela/arquivo" || die "não criei a sentinela"
ln -s "$sandbox/vazio" "$sandbox/link" || die "não criei o symlink"
cp "$repo/scripts/test-install.sh" "$repo/scripts/test-third-party-licenses.sh" \
  "$sandbox/repo/scripts/" || die "não copiei os scripts"

for name in rm cp mv ln mkdir chmod tar sed env go bash; do
  printf '#!/bin/sh\necho "%s $*" >>"%s"\n' "$name" "$log" >"$stubs/$name"
done
# os três só leem, e os scripts precisam deles até a guarda
for name in dirname uname ls; do
  printf '#!/bin/sh\nexec %s "$@"\n' "$(command -v "$name")" >"$stubs/$name"
done
# shellcheck disable=SC2016 # as variáveis são do dublê
printf '#!/bin/sh\nprintf %%s "$FAKE_MKTEMP_OUT"\nexit "$FAKE_MKTEMP_RC"\n' >"$stubs/mktemp"
chmod +x "$stubs"/* || die "não montei os dublês"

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

# run <script> <rc do mktemp> <saída do mktemp>: deixa o código de saída em $rc.
run() {
  : >"$log"
  (cd "$sandbox/cwd" &&
    PATH="$stubs" FAKE_MKTEMP_RC="$2" FAKE_MKTEMP_OUT="$3" \
      "$BASH" "$sandbox/repo/scripts/$1" >"$sandbox/out" 2>"$sandbox/err")
  rc=$?
}

# aborts <script> <caso> <rc do mktemp> <saída do mktemp> <mensagem>
aborts() {
  run "$1" "$3" "$4"
  check "$1, $2: rc diferente de zero" test "$rc" -ne 0
  check "$1, $2: não copia, remove nem altera" test ! -s "$log"
  check "$1, $2: diz o motivo" grep -q "$5" "$sandbox/err"
}

for script in test-install.sh test-third-party-licenses.sh; do
  none="não criou o diretório"
  bad="caminho temporário inválido"
  aborts "$script" "mktemp falha" 1 "" "$none"
  aborts "$script" "mktemp falha e imprime um caminho" 1 "$sandbox/sentinela" "$none"
  aborts "$script" "caminho vazio" 0 "" "$bad"
  aborts "$script" "caminho que não existe" 0 "$sandbox/nao-existe" "$bad"
  aborts "$script" "caminho relativo" 0 "relativo" "$bad"
  aborts "$script" "symlink" 0 "$sandbox/link" "$bad"
  aborts "$script" "diretório com conteúdo" 0 "$sandbox/sentinela" "$bad"
  aborts "$script" "raiz do sistema" 0 "/" "$bad"

  # com um diretório válido o script segue, e os dublês anotam: sem isto, um
  # registro vazio não provaria nada
  mkdir "$sandbox/valido-$script" || die "não criei o diretório válido"
  run "$script" 0 "$sandbox/valido-$script"
  check "$script, diretório válido: segue e limpa só ele" \
    grep -qx "rm -rf $sandbox/valido-$script" "$log"
done

check "o diretório com conteúdo fica intacto" \
  test "$(cat "$sandbox/sentinela/arquivo")" = "intacto"

exit $fail
