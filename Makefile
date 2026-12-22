# Atalhos de desenvolvimento: make (ou make help) lista os comandos.

# config e banco de desenvolvimento, para não mexer nos reais
DEV := .dev
# gravação dos GIFs do README: binário, config e banco descartáveis
DEMO := $(DEV)/demo
# jogos gravados; GIFS=blocks regrava só um
GIFS ?= snake typer blocks

.DEFAULT_GOAL := help
.PHONY: help dev test lint sounds gif

help: ## lista os comandos
	@grep -E '^[a-z-]+:.*## ' Makefile | awk -F':.*## ' '{printf "  %-6s %s\n", $$1, $$2}'

dev: ## abre o menu sem instalar; ARGS=snake abre um jogo direto
	@mkdir -p $(DEV)
	@for f in conf/*.yaml.example; do \
		d=$(DEV)/$$(basename $$f .example); test -f $$d || cp $$f $$d; \
	done
	GAMES_CLI_CONF=$(DEV) GAMES_CLI_DB=$(DEV)/scores.db GAMES_CLI_SOUNDS=sounds go run ./cmd/games $(ARGS)

test: ## testes com -race
	go test -race ./...

lint: ## go vet e golangci-lint
	go vet ./...
	golangci-lint run

sounds: ## regera os .wav de sounds/ (scripts/sounds)
	go run ./scripts/sounds sounds

gif: ## regrava os GIFs e os prints do README (precisa de vhs e python3)
	@command -v vhs >/dev/null || { echo "falta o vhs: brew install vhs" >&2; exit 1; }
	@test -x $(DEV)/venv/bin/python || python3 -m venv $(DEV)/venv
	@$(DEV)/venv/bin/python -c 'import pyte' 2>/dev/null || $(DEV)/venv/bin/pip install -q pyte==0.8.2
	@rm -rf $(DEMO) && mkdir -p $(DEMO)/bin $(DEMO)/conf
	go build -o $(DEMO)/games ./cmd/games
	@cp scripts/demo/games $(DEMO)/bin/games
	@cp scripts/demo/*.yaml $(DEMO)/conf/
	for game in $(GIFS); do \
		PATH="$(CURDIR)/$(DEMO)/bin:$$PATH" GAMES_CLI_CONF="$(CURDIR)/$(DEMO)/conf" \
			GAMES_CLI_DB="$(CURDIR)/$(DEMO)/scores.db" vhs scripts/demo/$$game.tape || exit 1; \
	done
