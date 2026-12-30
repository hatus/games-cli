#!/usr/bin/env bash
set -euo pipefail

# =============================================================================
# install.sh — instala o games-cli para o usuário atual. Idempotente.
#
#   curl -fsSL https://raw.githubusercontent.com/hatus/games-cli/main/install.sh | bash
#
#   1. Baixa o release (último, ou o de GAMES_CLI_VERSION) e confere o sha256
#      contra o checksums.txt do mesmo release.
#   2. Instala o binário em ~/.local/bin/games. Troca um symlink ou um binário
#      do próprio games-cli; qualquer outro arquivo ali nunca é sobrescrito.
#   3. Copia cada conf/*.yaml.example do release para o diretório da config,
#      só se o arquivo ainda não existir.
#   4. Copia os sons dos jogos (sounds/*.wav) para o diretório de dados,
#      sempre por cima.
#   5. Copia os avisos de licença de terceiros (THIRD_PARTY_LICENSES) para o
#      diretório de dados, quando o release os traz.
#
# Ambiente:
#   GAMES_CLI_VERSION   versão a instalar, sem o "v" (padrão: a mais recente)
#   GAMES_CLI_BASE_URL  base dos releases (padrão: o repo no GitHub); usado
#                       nos testes com file://
#   GAMES_CLI_CONF      diretório da config (padrão: $XDG_CONFIG_HOME/games-cli,
#                       ou ~/.config/games-cli)
#   GAMES_CLI_SOUNDS    diretório dos sons (padrão:
#                       $XDG_DATA_HOME/games-cli/sounds, ou
#                       ~/.local/share/games-cli/sounds)
#   HOME                destino da instalação; precisa ser absoluto
#   XDG_CONFIG_HOME, XDG_DATA_HOME  só valem se forem caminhos absolutos
# Saída: 0 ok; 1 se algo falhou ou se o destino é um arquivo alheio.
# Compatível com o bash 3.2 do macOS. O corpo fica em main(), chamada na última
# linha: um download cortado não executa nada pela metade.
# =============================================================================

readonly REPO_URL="https://github.com/hatus/games-cli/releases"
# Caminho do módulo gravado pelo Go em todo binário: reconhece o binário do
# games-cli sem executá-lo.
readonly MODULE_MARK="github.com/hatus/games-cli/cmd/games"
readonly BIN_DIR="${HOME:-}/.local/bin"
readonly TARGET="$BIN_DIR/games"

tmp=""
new_bin="" # cópia ao lado do destino, até o mv
APP_DIR="" # saída do app_dir

ok() { printf '  ok  %s\n' "$*"; }
warn() { printf '  !!  %s\n' "$*" >&2; }
die() {
  warn "$*"
  exit 1
}

# shellcheck disable=SC2329 # chamada pelo trap EXIT
cleanup() {
  if [[ -n "$tmp" ]]; then
    rm -rf "$tmp"
  fi
  if [[ -n "$new_bin" ]]; then
    rm -f "$new_bin"
  fi
}

# Imprime "<os>_<arch>" no formato dos nomes dos arquivos do release.
platform() {
  local os arch
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) die "sistema não suportado: $(uname -s) (só macOS e Linux)" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "arquitetura não suportada: $(uname -m) (só amd64 e arm64)" ;;
  esac
  printf '%s_%s' "$os" "$arch"
}

release_base() {
  local base="${GAMES_CLI_BASE_URL:-$REPO_URL}"
  if [[ -n "${GAMES_CLI_VERSION:-}" ]]; then
    printf '%s/download/v%s' "$base" "${GAMES_CLI_VERSION#v}"
  else
    printf '%s/latest/download' "$base"
  fi
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    die "preciso de sha256sum ou shasum para conferir o download"
  fi
}

# download <arquivo> <destino>: baixa <arquivo> do release.
download() {
  curl -fsSL --retry 3 -o "$2" "$(release_base)/$1" ||
    die "não consegui baixar $(release_base)/$1"
}

# fetch_release <dir>: baixa o arquivo da plataforma, confere o sha256 e extrai
# em <dir>.
fetch_release() {
  local dir="$1" archive expected actual
  archive="games_$(platform).tar.gz"

  download checksums.txt "$dir/checksums.txt"
  download "$archive" "$dir/$archive"

  expected="$(awk -v f="$archive" '$2 == f { print $1 }' "$dir/checksums.txt")"
  [[ -n "$expected" ]] || die "$archive não consta no checksums.txt"
  actual="$(sha256_of "$dir/$archive")"
  [[ "$expected" == "$actual" ]] || die "sha256 de $archive não confere (esperado $expected, veio $actual)"
  ok "sha256 de $archive conferido"

  mkdir "$dir/out"
  tar -xzf "$dir/$archive" -C "$dir/out"
  [[ -f "$dir/out/games" ]] || die "$archive não contém o binário games"
}

is_ours() {
  grep -aq "$MODULE_MARK" "$1"
}

# replaceable: sai com 0 se o destino pode ser trocado; com 1, e um aviso, se é
# um diretório ou um arquivo que não é do games-cli. Fica fora do install_bin
# porque chamada em `||` ou `if` o set -e deixa de valer dentro da função, e
# um cp que falhasse não pararia mais a instalação.
replaceable() {
  # -d antes de -L: -d segue o symlink, e o mv poria o binário dentro de um
  # diretório apontado por symlink em vez de trocar o symlink.
  if [[ -d "$TARGET" ]]; then
    warn "$TARGET é um diretório: não mexo (remova-o e rode de novo)"
    return 1
  elif [[ -L "$TARGET" ]]; then
    ok "$TARGET é um symlink (-> $(readlink "$TARGET")): será trocado"
  elif [[ -e "$TARGET" ]] && ! is_ours "$TARGET"; then
    warn "$TARGET existe e não é do games-cli: não sobrescrevo (remova-o e rode de novo)"
    return 1
  fi
}

# install_bin <binário>: coloca o binário em ~/.local/bin/games.
install_bin() {
  mkdir -p "$BIN_DIR"

  # Copia ao lado e renomeia: troca atômica, e o rename substitui o próprio
  # symlink em vez de escrever no arquivo para onde ele aponta.
  new_bin="$TARGET.new.$$"
  cp "$1" "$new_bin"
  chmod 755 "$new_bin"
  mv -f "$new_bin" "$TARGET"
  ok "$TARGET instalado ($("$TARGET" --version))"

  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *) warn "$BIN_DIR não está no PATH: adicione-o ao seu shell" ;;
  esac
}

# seed_conf <dir do release extraído>: cria as configs a partir dos exemplos.
seed_conf() {
  local from="$1/conf" conf_dir example name dest
  app_dir "${XDG_CONFIG_HOME:-}" .config
  conf_dir="${GAMES_CLI_CONF:-$APP_DIR}"
  mkdir -p "$conf_dir"
  for example in "$from"/*.yaml.example; do
    [[ -e "$example" ]] || continue
    name="$(basename "$example" .example)"
    dest="$conf_dir/$name"
    if [[ -e "$dest" || -L "$dest" ]]; then
      ok "$dest mantido"
    else
      cp "$example" "$dest"
      ok "$dest criado a partir do exemplo"
    fi
  done
}

# app_dir <valor da variável XDG> <padrão dentro de $HOME>: deixa em $APP_DIR o
# diretório do games-cli, resolvido como o programa: a variável, se for absoluta;
# senão $HOME, que main exige absoluto. O caminho é limpo como o filepath.Join do
# Go ("..", "." e "//" são resolvidos no texto, sem seguir links). Sai por
# variável porque $(...) cortaria quebras de linha do fim.
app_dir() {
  local rest part
  case "$1" in
    /*) rest="$1" ;;
    *) rest="$HOME/$2" ;;
  esac
  rest="$rest/games-cli/"
  APP_DIR=""
  while [[ -n "$rest" ]]; do
    part="${rest%%/*}"
    rest="${rest#*/}"
    case "$part" in
      "" | .) ;;
      ..) APP_DIR="${APP_DIR%/*}" ;;
      *) APP_DIR="$APP_DIR/$part" ;;
    esac
  done
}

# install_sounds <dir do release extraído>: copia os sons dos jogos, sempre por
# cima: são da versão instalada, não são config.
install_sounds() {
  local from="$1/sounds" dir file dest
  if [[ ! -d "$from" ]]; then
    ok "release sem sons: os jogos usam o que já houver ou o sino do terminal"
    return 0
  fi
  app_dir "${XDG_DATA_HOME:-}" .local/share
  dir="${GAMES_CLI_SOUNDS:-$APP_DIR/sounds}"
  mkdir -p "$dir"
  for file in "$from"/*.wav; do
    [[ -e "$file" ]] || continue
    dest="$dir/${file##*/}"
    rm -f "$dest" # um symlink é trocado, sem escrever no arquivo apontado
    cp "$file" "$dest"
  done
  ok "sons instalados em $dir"
}

# install_licenses <dir do release extraído>: copia os avisos de licença de
# terceiros. Releases antigos não os trazem.
install_licenses() {
  local file="$1/THIRD_PARTY_LICENSES" dir dest
  [[ -f "$file" ]] || return 0
  app_dir "${XDG_DATA_HOME:-}" .local/share
  dir="$APP_DIR"
  dest="$dir/THIRD_PARTY_LICENSES"
  mkdir -p "$dir"
  rm -f "$dest" # um symlink é trocado, sem escrever no arquivo apontado
  cp "$file" "$dest"
  ok "avisos de licença de terceiros em $dest"
}

main() {
  # com HOME relativo, a instalação iria parar no diretório atual
  case "${HOME:-}" in
    /*) ;;
    *) die "HOME precisa ser um caminho absoluto" ;;
  esac
  command -v curl >/dev/null 2>&1 || die "preciso do curl"
  tmp="$(mktemp -d)"
  trap cleanup EXIT

  local status=0
  fetch_release "$tmp"
  if replaceable; then
    install_bin "$tmp/out/games"
  else
    status=1
  fi
  seed_conf "$tmp/out"
  install_sounds "$tmp/out"
  install_licenses "$tmp/out"
  exit "$status"
}

main "$@"
