#!/usr/bin/env bash
# Prova que o test-install.sh e o test-third-party-licenses.sh param, sem copiar,
# remover ou alterar nada, quando o mktemp -d falha ou devolve um caminho que não
# serve. Roda cópias deles num repositório falso, com um PATH só de dublês: os
# que alterariam arquivos ou chamariam outro programa apenas anotam a chamada.
# O código dos dublês é fixo: os caminhos chegam por variáveis de ambiente.
#
# Sai com 0 se tudo passar, 1 se algo falhar e 77 se a prova for pulada.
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
  echo "PULADO test-temp-guard: a raiz do sistema é gravável"
  exit 77
fi

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || die "não achei o repositório"

tmp=$(mktemp -d) || die "o mktemp -d não criou o diretório temporário"
if ! { [[ "$tmp" == /* && -d "$tmp" && ! -L "$tmp" && -O "$tmp" ]] &&
  contents=$(ls -A "$tmp") && [[ -z "$contents" ]] &&
  sandbox=$(cd "$tmp" && pwd -P); }; then
  die "caminho temporário inválido: '$tmp'"
fi
trap 'rm -rf "${sandbox:?}"' EXIT
# os dublês são achados pelo PATH, que separa as entradas por ":", e o grep -F
# trata cada linha do padrão como um padrão à parte
case $sandbox in
  *:* | *$'\n'*) die "caminho temporário com ':' ou quebra de linha: '$sandbox'" ;;
esac

stubs="$sandbox/bin"
log="$sandbox/ops.log"
mkdir -p "$stubs" "$sandbox/repo/scripts" "$sandbox/cwd/relativo" \
  "$sandbox/sentinela" "$sandbox/vazio" || die "não montei o ambiente"
echo "intacto" >"$sandbox/sentinela/arquivo" || die "não criei a sentinela"
ln -s "$sandbox/vazio" "$sandbox/link" || die "não criei o symlink"
cp "$repo/scripts/test-install.sh" "$repo/scripts/test-third-party-licenses.sh" \
  "$sandbox/repo/scripts/" || die "não copiei os scripts"

real_path=$PATH

# make_stubs <diretório>
make_stubs() {
  local dir=$1 name
  mkdir -p "$dir" || die "não criei o diretório dos dublês"
  for name in rm cp mv ln mkdir chmod tar sed env go bash; do
    cat >"$dir/$name" <<'EOF' || die "não montei os dublês"
#!/bin/sh
printf '%s\n' "${0##*/} $*" >>"${TEMP_GUARD_LOG:?}"
EOF
  done
  # os três só leem, e os scripts precisam deles até a guarda
  for name in dirname uname ls; do
    cat >"$dir/$name" <<'EOF' || die "não montei os dublês"
#!/bin/sh
PATH=${TEMP_GUARD_PATH:?}
exec "${0##*/}" "$@"
EOF
  done
  cat >"$dir/mktemp" <<'EOF' || die "não montei os dublês"
#!/bin/sh
printf %s "$FAKE_MKTEMP_OUT"
exit "$FAKE_MKTEMP_RC"
EOF
  chmod +x "$dir"/* || die "não montei os dublês"
}
make_stubs "$stubs"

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
    PATH="$stubs" TEMP_GUARD_PATH="$real_path" TEMP_GUARD_LOG="$log" \
      FAKE_MKTEMP_RC="$2" FAKE_MKTEMP_OUT="$3" \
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
    grep -Fqx -- "rm -rf $sandbox/valido-$script" "$log"
done

check "o diretório com conteúdo fica intacto" \
  test "$(cat "$sandbox/sentinela/arquivo")" = "intacto"

# caminhos são só dados: dublês, registro e diretório temporário ficam num
# diretório de nome hostil. Os comandos injetados usam só builtins do sh, porque
# os dublês rodam sem PATH para outros programas.
# shellcheck disable=SC2016 # os nomes são literais
hostile=(
  'com espaço'
  'var-$FAKE_MKTEMP_RC'
  'subst-$(>INJETADO-subst)'
  'crase-`>INJETADO-crase`'
  'aspas-"; >INJETADO-aspas; echo "'
  "apostrofo-'; >INJETADO-apostrofo; '"
  'separador; >INJETADO-separador & |'
  'barra-\c\n\t'
  'glob-[x]*?'
)
# destino para onde o registro iria se $FAKE_MKTEMP_RC fosse expandido
mkdir -p "$sandbox/hostil/var-0" || die "não criei a isca"

for name in "${hostile[@]}"; do
  dir="$sandbox/hostil/$name"
  stubs="$dir/bin"
  log="$dir/ops.log"
  make_stubs "$stubs"
  mkdir "$dir/valido" || die "não criei o diretório válido"
  run test-third-party-licenses.sh 0 "$dir/valido"
  check "caminho '$name': registro literal no destino" \
    grep -Fqx -- "rm -rf $dir/valido" "$log"
  check "caminho '$name': nada é interpretado" \
    test -z "$(find "$sandbox" -name 'INJETADO*')"
  # um marcador deixado por um caso não pode reprovar os seguintes
  find "$sandbox" -name 'INJETADO*' -exec rm -f {} + || die "não removi o marcador"
done

check "o registro não é desviado para outro diretório" \
  test ! -e "$sandbox/hostil/var-0/ops.log"

exit $fail
