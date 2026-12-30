#!/usr/bin/env bash
# Testa o install.sh contra um release local (file://), com HOME temporário.
# Casos: instalação limpa, repetição, atualização com config mantida, versão
# fixada, symlink antigo, arquivo alheio, sha256 errado, avisos de licença e
# pacote antigo sem eles.
#
# Uso: scripts/test-install.sh   (precisa de go, curl e tar)
set -u
# compila como no release; defina GOWORK para testar contra um go-libs local
export GOWORK="${GOWORK:-off}"

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
# Nada é copiado, removido ou alterado antes de o diretório temporário estar
# criado e conferido: caminho absoluto, do usuário e vazio.
die() {
  printf 'test-install: %s\n' "$*" >&2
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

case "$(uname -s)" in Darwin) os=darwin ;; *) os=linux ;; esac
case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; *) arch=arm64 ;; esac
archive="games_${os}_${arch}.tar.gz"

# release <dir> <versão> [sem-avisos]: monta <dir>/latest/download e
# <dir>/download/v<versão> com um binário real (go build) e o checksums.txt. Com
# "sem-avisos", o pacote sai como os anteriores aos avisos de licença.
release() {
  local dir=$1 version=$2 stage="${work:?}/stage-$2"
  [[ "$dir" == "$work"/* ]] || die "release fora do diretório temporário: '$dir'"
  rm -rf "$stage" "$dir"
  mkdir -p "$stage/conf" "$dir/latest/download" "$dir/download/v$version"
  (cd "$repo" && go build -ldflags "-X main.version=$version" -o "$stage/games" ./cmd/games) || exit 1
  cp "$repo"/conf/*.yaml.example "$stage/conf/"
  mkdir -p "$stage/sounds"
  cp "$repo"/sounds/*.wav "$stage/sounds/"
  cp "$repo/LICENSE" "$repo/README.md" "$stage/"
  if [[ "${3:-}" != sem-avisos ]]; then
    echo "avisos $version" >"$stage/THIRD_PARTY_LICENSES"
  fi
  tar -czf "$dir/latest/download/$archive" -C "$stage" .
  {
    printf '%s  %s\n' "0000000000000000000000000000000000000000000000000000000000000000" "games_outro_arch.tar.gz"
    (cd "$dir/latest/download" && if command -v sha256sum >/dev/null; then sha256sum "$archive"; else shasum -a 256 "$archive"; fi)
  } >"$dir/latest/download/checksums.txt"
  cp "$dir/latest/download/"* "$dir/download/v$version/"
}

# inst <release> [env...]: roda o install.sh com HOME=$work/home e deixa o
# código de saída em $rc.
inst() {
  local rel=$1
  shift
  env -u GAMES_CLI_CONF -u XDG_CONFIG_HOME -u GAMES_CLI_VERSION \
    -u GAMES_CLI_SOUNDS -u XDG_DATA_HOME \
    HOME="$work/home" GAMES_CLI_BASE_URL="file://$rel" "$@" \
    bash "$repo/install.sh" >"$work/out" 2>"$work/err"
  rc=$?
}

newhome() {
  rm -rf "${work:?}/home"
  mkdir -p "$work/home"
}

bin="$work/home/.local/bin/games"
conf="$work/home/.config/games-cli"
sounds="$work/home/.local/share/games-cli/sounds"
notices="$work/home/.local/share/games-cli/THIRD_PARTY_LICENSES"

release "$work/rel1" 0.0.1
release "$work/rel2" 0.0.2

# 1. instalação limpa
newhome
inst "$work/rel1"
check "instalação limpa: rc 0" test "$rc" -eq 0
check "instalação limpa: binário executa e informa a versão" test "$("$bin" --version)" = "games 0.0.1"
check "instalação limpa: cria games.yaml" test -f "$conf/games.yaml"
check "instalação limpa: cria snake.yaml" test -f "$conf/snake.yaml"
check "instalação limpa: não deixa arquivo temporário" test "$(find "$work/home/.local/bin" -type f | wc -l)" -eq 1

check "instalação limpa: instala os sons" cmp -s "$repo/sounds/eat1.wav" "$sounds/eat1.wav"

# 2. repetição não muda nada
inst "$work/rel1"
check "repetição: rc 0" test "$rc" -eq 0
check "repetição: mantém a config" grep -q "mantido" "$work/out"

# 3. atualização mantém a config editada
echo "# minha" >>"$conf/snake.yaml"
echo "velho" >"$sounds/eat1.wav"
echo "meu" >"$work/meu.wav"
ln -sf "$work/meu.wav" "$sounds/died.wav"
inst "$work/rel2"
check "atualização: rc 0" test "$rc" -eq 0
check "atualização: versão nova" test "$("$bin" --version)" = "games 0.0.2"
check "atualização: config editada preservada" grep -q "^# minha" "$conf/snake.yaml"
check "atualização: sobrescreve os sons" cmp -s "$repo/sounds/eat1.wav" "$sounds/eat1.wav"
check "atualização: troca o symlink de um som" test ! -L "$sounds/died.wav"
check "atualização: alvo do symlink intacto" test "$(cat "$work/meu.wav")" = "meu"

# 4. versão fixada usa download/v<versão>
newhome
inst "$work/rel1" GAMES_CLI_VERSION=0.0.1
check "versão fixada: rc 0" test "$rc" -eq 0
check "versão fixada: instala a pedida" test "$("$bin" --version)" = "games 0.0.1"
inst "$work/rel1" GAMES_CLI_VERSION=9.9.9
check "versão fixada inexistente: rc 1" test "$rc" -eq 1

# 5. GAMES_CLI_CONF e XDG_CONFIG_HOME mandam na config
newhome
inst "$work/rel1" GAMES_CLI_CONF="$work/conf-x"
check "GAMES_CLI_CONF: cria a config lá" test -f "$work/conf-x/games.yaml"
newhome
inst "$work/rel1" XDG_CONFIG_HOME="$work/xdg"
check "XDG_CONFIG_HOME: cria a config lá" test -f "$work/xdg/games-cli/games.yaml"

# 5b. GAMES_CLI_SOUNDS e XDG_DATA_HOME mandam nos sons
newhome
inst "$work/rel1" XDG_DATA_HOME="$work/data"
check "XDG_DATA_HOME: instala os sons lá" test -f "$work/data/games-cli/sounds/eat1.wav"
newhome
inst "$work/rel1" GAMES_CLI_SOUNDS="$work/sons"
check "GAMES_CLI_SOUNDS: instala os sons lá" test -f "$work/sons/eat1.wav"

# 6. symlink antigo é trocado, e o alvo dele fica intacto
newhome
mkdir -p "$work/home/.local/bin" "$work/old-repo/bin"
echo "programa antigo" >"$work/old-repo/bin/games"
ln -s "$work/old-repo/bin/games" "$bin"
inst "$work/rel1"
check "symlink antigo: rc 0" test "$rc" -eq 0
check "symlink antigo: vira arquivo comum" test ! -L "$bin"
check "symlink antigo: alvo intacto" test "$(cat "$work/old-repo/bin/games")" = "programa antigo"
check "symlink antigo: binário novo funciona" test "$("$bin" --version)" = "games 0.0.1"

# 7. arquivo alheio nunca é sobrescrito
newhome
mkdir -p "$work/home/.local/bin"
echo "outro programa" >"$bin"
inst "$work/rel1"
check "arquivo alheio: rc 1" test "$rc" -eq 1
check "arquivo alheio: conteúdo preservado" test "$(cat "$bin")" = "outro programa"
check "arquivo alheio: avisa" grep -q "não sobrescrevo" "$work/err"

# 7b. destino que é diretório também não é tocado
newhome
mkdir -p "$bin"
inst "$work/rel1"
check "destino diretório: rc 1" test "$rc" -eq 1
check "destino diretório: continua diretório" test -d "$bin"

# 8. sha256 errado: nada é instalado
newhome
release "$work/rel-bad" 0.0.3
sed -i.bak "s/^[0-9a-f]\{64\}  $archive/$(printf '1%.0s' $(seq 64))  $archive/" "$work/rel-bad/latest/download/checksums.txt"
inst "$work/rel-bad"
check "sha256 errado: rc 1" test "$rc" -eq 1
check "sha256 errado: não instala" test ! -e "$bin"
check "sha256 errado: avisa" grep -q "não confere" "$work/err"

# 9. release que não existe
newhome
inst "$work/nao-existe"
check "sem release: rc 1" test "$rc" -eq 1
check "sem release: não instala" test ! -e "$bin"

# 10. falha ao trocar o binário: não deixa arquivo temporário
newhome
mkdir -p "$work/shim"
printf '#!/bin/sh\nexit 1\n' >"$work/shim/mv"
chmod +x "$work/shim/mv"
inst "$work/rel1" PATH="$work/shim:$PATH"
check "mv falha: rc 1" test "$rc" -eq 1
check "mv falha: não deixa arquivo temporário" test "$(find "$work/home/.local/bin" -type f | wc -l)" -eq 0

# 11. avisos de licença: instalados, atualizados e sem escrever através de symlink
newhome
inst "$work/rel1"
check "avisos: instalados no diretório de dados" test "$(cat "$notices")" = "avisos 0.0.1"
echo "meu" >"$work/meus-avisos"
ln -sf "$work/meus-avisos" "$notices"
inst "$work/rel2"
check "avisos: atualizados" test "$(cat "$notices")" = "avisos 0.0.2"
check "avisos: troca o symlink" test ! -L "$notices"
check "avisos: alvo do symlink intacto" test "$(cat "$work/meus-avisos")" = "meu"
newhome
inst "$work/rel1" XDG_DATA_HOME="$work/data-avisos"
check "XDG_DATA_HOME: instala os avisos lá" test -f "$work/data-avisos/games-cli/THIRD_PARTY_LICENSES"
newhome
inst "$work/rel1" GAMES_CLI_SOUNDS="$work/sons-avisos"
check "GAMES_CLI_SOUNDS: não move os avisos" test -f "$notices"

# 12. pacote antigo, sem os avisos
release "$work/rel-antigo" 0.0.4 sem-avisos
newhome
inst "$work/rel-antigo"
check "pacote sem avisos: rc 0" test "$rc" -eq 0
check "pacote sem avisos: instala o binário" test "$("$bin" --version)" = "games 0.0.4"
check "pacote sem avisos: não cria o arquivo" test ! -e "$notices"
check "pacote sem avisos: nada no stderr além do PATH" test "$(grep -vc 'não está no PATH' "$work/err")" -eq 0

# A matriz XDG do programa: a variável vale se for absoluta; senão, $HOME. O
# instalador roda num diretório vazio, que tem de continuar vazio. Com HOME que
# não é absoluto, ele para antes de gravar qualquer coisa.
xdg_case() { # xdg_case <descrição> <variável> <config esperada> <dados esperados>
  newhome
  xdg_newcwd
  inst "$work/rel1" XDG_CONFIG_HOME="$2" XDG_DATA_HOME="$2"
  check "$1: rc 0" test "$rc" -eq 0
  check "$1: config" test -n "$(compgen -G "$3/games-cli/*.yaml")"
  check "$1: sons" test -d "$4/games-cli/sounds"
  check "$1: avisos" test -f "$4/games-cli/THIRD_PARTY_LICENSES"
  check "$1: nada no diretório atual" test -z "$(ls -A "$work/cwd")"
}

xdg_refused() { # xdg_refused <descrição> <variável> <HOME>
  newhome
  xdg_newcwd
  inst "$work/rel1" XDG_CONFIG_HOME="$2" XDG_DATA_HOME="$2" HOME="$3"
  check "$1: rc 1" test "$rc" -eq 1
  check "$1: avisa" grep -q "HOME precisa ser um caminho absoluto" "$work/err"
  check "$1: nada no diretório atual" test -z "$(ls -A "$work/cwd")"
  check "$1: nada no XDG" test ! -e "$work/xdg"
  check "$1: nada no HOME" test -z "$(ls -A "$work/home")"
}

# um diretório atual vazio por caso
xdg_newcwd() {
  cd "$work" || die "não entrei no diretório temporário"
  rm -rf "${work:?}/cwd" "${work:?}/xdg"
  mkdir "$work/cwd"
  cd "$work/cwd" || die "não entrei no diretório de teste"
}

previous=$PWD
xdg_case "XDG absoluto" "$work/xdg" "$work/xdg" "$work/xdg"
xdg_case "XDG relativo" rel "$work/home/.config" "$work/home/.local/share"
xdg_case "XDG vazio" "" "$work/home/.config" "$work/home/.local/share"
xdg_refused "HOME relativo, XDG absoluto" "$work/xdg" rel-home
xdg_refused "HOME relativo, XDG relativo" rel rel-home
xdg_refused "HOME vazio, XDG vazio" "" ""

# HOME ausente: o inst sempre o define, então chama o script direto
newhome
xdg_newcwd
env -u HOME GAMES_CLI_BASE_URL="file://$work/rel1" bash "$repo/install.sh" >"$work/out" 2>"$work/err"
rc=$?
check "HOME ausente: rc 1" test "$rc" -eq 1
check "HOME ausente: avisa" grep -q "HOME precisa ser um caminho absoluto" "$work/err"
check "HOME ausente: nada no diretório atual" test -z "$(ls -A "$work/cwd")"

# o caminho é o mesmo que o programa calcula: ".." sai do texto sem seguir o
# link, e a quebra de linha do fim faz parte do nome
newhome
xdg_newcwd
mkdir -p "$work/xdg/alvo/filho"
ln -s "$work/xdg/alvo/filho" "$work/xdg/link"
inst "$work/rel1" XDG_CONFIG_HOME="$work/xdg/link/.." XDG_DATA_HOME="$work/xdg/fim"$'\n'
check "XDG com link/..: rc 0" test "$rc" -eq 0
check "XDG com link/..: config onde o programa procura" test -d "$work/xdg/games-cli"
check "XDG com quebra de linha: dados onde o programa procura" test -d "$work/xdg/fim"$'\n'"/games-cli/sounds"
cd "$previous" || die "não voltei do diretório de teste"

# 13. os testes param, sem tocar em nada, se o mktemp -d falhar. A guarda sai com
# 77 quando é pulada, o que não conta como aprovação nem como falha
"$BASH" "$repo/scripts/test-temp-guard.sh"
guard=$?
if [[ $guard -eq 77 ]]; then
  echo "PULADO guarda do diretório temporário"
else
  check "guarda do diretório temporário" test "$guard" -eq 0
fi

exit $fail
