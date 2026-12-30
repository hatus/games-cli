#!/usr/bin/env bash
# Confere os pacotes que o goreleaser deixou em dist/: os quatro existem e cada
# um traz o binário, a licença, os avisos de terceiros, os exemplos de config e
# os sons.
#
# Uso: goreleaser release --snapshot --clean && scripts/check-packages.sh
set -euo pipefail
export LC_ALL=C

cd "$(dirname "${BASH_SOURCE[0]}")/.."

expected=$(printf '%s\n' games LICENSE README.md THIRD_PARTY_LICENSES conf/*.yaml.example sounds/*.wav | sort)

fail=0
for platform in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64; do
  archive="dist/games_$platform.tar.gz"
  if [[ ! -f "$archive" ]]; then
    printf 'FALHA %s não existe\n' "$archive"
    fail=1
  elif difference=$(diff <(printf '%s\n' "$expected") <(tar -tzf "$archive" | sort)); then
    printf 'ok    %s\n' "$archive"
  else
    printf 'FALHA %s: conteúdo diferente do esperado\n%s\n' "$archive" "$difference"
    fail=1
  fi
done

exit $fail
