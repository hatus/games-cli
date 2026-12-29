#!/usr/bin/env bash
# Gera THIRD_PARTY_LICENSES: os textos de licença e avisos do Go e de cada
# módulo de terceiros compilado no binário, na união das quatro plataformas do
# release. O goreleaser o roda antes do build e o põe em cada pacote.
#
# Uso: scripts/third-party-licenses.sh   (precisa de go e dos módulos baixados
# ou de rede)
# Saída: 0 ok; diferente de 0 se algum módulo, ou o Go, não tiver licença. Nesse
# caso não sobra THIRD_PARTY_LICENSES nenhum.
set -euo pipefail
export LC_ALL=C # mesma ordem de arquivos e módulos em qualquer máquina
export GOWORK="${GOWORK:-off}"
shopt -s nullglob nocaseglob

readonly PACKAGE=./cmd/games
readonly OUTPUT=THIRD_PARTY_LICENSES
# Módulos do mesmo titular deste repositório: não são de terceiros.
readonly OWN_MODULES='^github[.]com/hatus/'

cd "$(dirname "${BASH_SOURCE[0]}")/.."
rm -f "$OUTPUT"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

die() {
  printf 'third-party-licenses: %s\n' "$*" >&2
  exit 1
}

# notices <dir>: os arquivos de licença, aviso e autoria que estão em <dir>.
notices() {
  local file
  for file in "$1"/{LICENSE,LICENCE,COPYING,UNLICENSE,NOTICE,PATENTS,AUTHORS,CONTRIBUTORS}*; do
    if [[ -f "$file" && "$file" != *.go ]]; then
      printf '%s\n' "$file"
    fi
  done
}

# append <título> <arquivo>
append() {
  printf '\n%s\n%s\n%s\n\n' "$rule" "$1" "$rule"
  cat "$2"
}

# Uma linha por pacote compilado: módulo, versão, dir do módulo, dir do pacote.
format='{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{"\t"}}{{$.Dir}}{{end}}{{end}}'
for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
  CGO_ENABLED=0 GOOS="${target%/*}" GOARCH="${target#*/}" \
    go list -deps -f "$format" "$PACKAGE" >>"$work/list"
done
awk -F '\t' -v own="$OWN_MODULES" 'NF && $1 !~ own' "$work/list" | sort -u >"$work/packages"
[[ -s "$work/packages" ]] || die "go list não achou módulo nenhum"

rule=$(printf '=%.0s' {1..78})
{
  printf 'Avisos de licença de terceiros\n\n'
  printf 'O binário deste pacote inclui o Go e os módulos abaixo, cada um sob a\n'
  printf 'própria licença, reproduzida a seguir.\n'
} >"$work/out"

# O Homebrew deixa o LICENSE do Go um nível acima do GOROOT.
goroot=$(go env GOROOT)
goversion=$(go env GOVERSION)
for name in LICENSE PATENTS; do
  file="$goroot/$name"
  [[ -f "$file" ]] || file="$goroot/../$name"
  [[ -f "$file" ]] || die "não achei o $name do Go em $goroot"
  append "Go $goversion: $name" "$file" >>"$work/out"
done

cut -f1-3 "$work/packages" | sort -u >"$work/modules"
while IFS=$'\t' read -r module version moddir; do
  # A raiz do módulo e cada diretório entre ela e um pacote compilado, onde
  # fica a licença de um código de terceiros embutido no módulo.
  {
    printf '%s\n' "$moddir"
    awk -F '\t' -v m="$module" '$1 == m { print $4 }' "$work/packages" |
      while read -r dir; do
        while [[ "$dir" == "$moddir"/* ]]; do
          printf '%s\n' "$dir"
          dir=${dir%/*}
        done
      done
  } | sort -u >"$work/dirs"

  has_license=""
  while read -r dir; do
    while read -r file; do
      # Só a licença do próprio módulo conta, na raiz: um LICENSE-3RD-PARTY ou
      # a licença de um código embutido não a substituem.
      if [[ "$dir" == "$moddir" ]]; then
        case "$(basename "$file" | tr '[:lower:]' '[:upper:]')" in
          LICENSE | LICENCE | COPYING | UNLICENSE) has_license=1 ;;
          LICENSE.MD | LICENSE.TXT | LICENCE.MD | LICENCE.TXT) has_license=1 ;;
          COPYING.MD | COPYING.TXT | UNLICENSE.MD | UNLICENSE.TXT) has_license=1 ;;
        esac
      fi
      append "$module $version: ${file#"$moddir"/}" "$file" >>"$work/out"
    done < <(notices "$dir")
  done <"$work/dirs"
  [[ -n "$has_license" ]] || die "o módulo $module $version não tem arquivo de licença"
done <"$work/modules"

mv "$work/out" "$OUTPUT"
printf 'third-party-licenses: %s com %d módulos\n' "$OUTPUT" "$(wc -l <"$work/modules")"
