# Comandos do projeto. A lista é contrato com os agentes (AGENTS.md e
# specs/011-verificacao-e-ci.md). O alvo deploy chega na Fase 4.

SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c

BIN    := bin/cxnetvpn
CMD    := ./cmd/cxnetvpn
CONFIG ?= config.example.toml
ARGS   ?=

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo desconhecido)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
# Avaliado só no build, para os outros alvos não chamarem git nem date.
LDFLAGS = -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.DEFAULT_GOAL := help
.PHONY: help tools build run fmt lint verify-quick verify-full clean

help: ## Lista os comandos
	@awk -F ':.*## ' '/^[a-z-]+:.*## / { printf "  %-14s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

tools: ## Confere as ferramentas e instala o hook de pre-commit
	@scripts/install-hooks.sh
	@scripts/verify.sh tools

build: ## Gera bin/cxnetvpn (linux/amd64, sem CGO)
	@test -d $(CMD) || { echo "erro: $(CMD) ainda não existe" >&2; exit 1; }
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) $(CMD)

run: ## Roda localmente (CONFIG=arquivo troca a configuração)
	@test -d $(CMD) || { echo "erro: $(CMD) ainda não existe" >&2; exit 1; }
	@test -f '$(CONFIG)' || { echo "erro: $(CONFIG) não encontrado; use CONFIG=caminho" >&2; exit 1; }
	@mkdir -p tmp
	go run $(CMD) serve --config '$(CONFIG)'

fmt: ## Formata o código Go
	@git ls-files -z --cached --others --exclude-standard '*.go' | \
		while IFS= read -r -d '' f; do if [[ -f $$f ]]; then printf '%s\0' "$$f"; fi; done | \
		xargs -0 -r gofmt -l -w --

lint: ## Roda o golangci-lint em tudo
	golangci-lint run --allow-parallel-runners ./...

verify-quick: ## Verifica só o que mudou (ARGS="-- ./pacote -run Teste")
	@scripts/verify.sh quick $(ARGS)

verify-full: ## Verifica tudo; obrigatório antes do PR (ARGS=--e2e)
	@scripts/verify.sh full $(ARGS)

clean: ## Remove o que o build e os testes geram (não toca em tmp/)
	rm -rf bin dist coverage.out coverage.html
