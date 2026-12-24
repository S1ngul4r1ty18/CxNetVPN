# 011 — Verificação e CI

Status: aprovada
Depende de: 001, 002

## Contexto

Os agentes precisam de um retorno rápido a cada tarefa e de uma verificação completa antes de qualquer coisa chegar ao `main`. Há dois níveis: o rápido, que olha só o que mudou, e o completo, que roda tudo, inclusive a rede simulada. O nível decide quanto da suíte roda, nunca se o teste é escrito.

## Requisitos

### Regras
- RF-01: toda mudança vem com o teste que a cobre.
- RF-02: `make verify-quick` é o padrão durante o desenvolvimento e ao concluir cada tarefa.
- RF-03: `make verify-full` roda antes de abrir PR, antes de release e quando o humano pedir ("verificação completa", "rode tudo").
- RF-04: o CI roda sempre o nível completo, em todo PR e no `main`.
- RF-05: ao terminar, o agente informa qual nível rodou e o resultado. Sub-agentes seguem a mesma regra: rápido por padrão, completo quando quem delegou pedir.

### Nível rápido — `make verify-quick`
- RF-06: considera o que mudou desde `git merge-base HEAD main`: commits, alterações não commitadas e arquivos novos.
- RF-07: roda, nesta ordem, **todos** os passos mesmo que um falhe:
  1. `gofmt -l` nos arquivos Go alterados;
  2. `go vet` nos pacotes alterados e nos que dependem deles;
  3. `golangci-lint` apenas sobre o que mudou (`--new-from-rev`);
  4. `go test` nos pacotes alterados e nos que dependem deles;
  5. `shellcheck` nos scripts alterados.
- RF-08: não roda build de release, testes de rede simulada, ponta a ponta nem a suíte inteira.
- RF-09: aceita alvos explícitos depois de `--`, para quando a heurística não achar o teste certo: `make verify-quick ARGS="-- ./internal/ipam -run TestConflito"`.
- RF-10: devolve código de saída diferente de zero se qualquer passo falhar.

### Nível completo — `make verify-full`
- RF-11: roda, parando na primeira falha:
  1. `gofmt -l` em tudo;
  2. `go vet ./...`;
  3. `golangci-lint run` em tudo;
  4. `go test -race ./...` com cobertura;
  5. verificação da cobertura mínima (RF-15);
  6. build (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64`);
  7. testes de rede simulada (`test/netns/`, com a marca de build `netns`, executados com privilégio);
  8. teste de backup e restauração;
  9. `govulncheck ./...`;
  10. `shellcheck` em todos os scripts.
- RF-12: `make verify-full ARGS=--e2e` acrescenta os testes de ponta a ponta: o binário real em um namespace de hub, com o painel percorrido por requisições HTTP (primeiro login, criar site, criar pessoa e dispositivo, conferir permissão no tráfego simulado).

### Resumo
- RF-13: ao fim, os dois níveis imprimem uma tabela com cada passo, o resultado (✓, ✗ ou pulado) e o tempo.

### Testes de banco
- RF-14: cada teste que usa banco abre um SQLite novo em diretório temporário e aplica todas as migrations. Não há banco compartilhado entre testes. A técnica de banco-modelo descrita na skill de origem vale para bancos servidor e não se aplica ao SQLite, em que criar um banco novo custa milissegundos.

### Cobertura
- RF-15: cobertura mínima de 80% de linhas em cada um destes pacotes: `internal/ipam`, `internal/firewall`, `internal/reconcile`, `internal/routeros`, `internal/clientconf`, `internal/auth`. Não há meta global.

### Rede simulada
- RF-16: `test/netns/` oferece um utilitário que monta, em network namespaces, um hub, N sites (cada um com uma rede de gerência e um "equipamento") e M dispositivos, ligados por pares de interfaces virtuais, usando o WireGuard do kernel.
- RF-17: os testes de rede simulada usam só endereços dos blocos de documentação e dos blocos padrão da VPN; nunca tocam as interfaces reais da máquina; limpam os namespaces ao terminar, inclusive em falha.
- RF-18: exigem privilégio. O script usa `sudo -n`; se não houver, o passo falha no completo e é marcado como pulado no rápido.

### Testes do painel
- RF-19: handlers testados com `net/http/httptest`, incluindo autorização por papel, CSRF e cabeçalhos. Não há testes com navegador no MVP.

### Qualidade de código
- RF-20: `.golangci.yml` habilita ao menos: `staticcheck`, `govet`, `errcheck`, `gosec`, `ineffassign`, `unused`, `gocritic`, `bodyclose`, `sqlclosecheck`, `noctx`.
- RF-21: hook de pre-commit (instalado por `make tools`) roda, nesta ordem, o `gitleaks` sobre o que está preparado para o commit (`gitleaks protect --staged --redact`, ou o equivalente da versão instalada) e `make verify-quick`; qualquer um dos dois que falhe impede o commit. Não se usa `--no-verify`. O hook existe desde a Fase 0, porque o repositório é público (ADR 0011).
- RF-22: um teste de arquitetura falha se a fronteira entre rede e painel for violada (spec 001).

### CI — GitHub Actions
- RF-23: fluxo `ci.yml`, em todo PR e em push no `main`: prepara Go na versão do `go.mod`, instala `wireguard-tools`, `nftables` e ferramentas, roda `make verify-full ARGS=--e2e`. Um PR só pode ser mesclado com este fluxo verde.
- RF-24: fluxo `release.yml`, em tag `v*`: roda o completo, compila o binário com versão, commit e data embutidos, gera `SHA256SUMS` e publica a Release.
- RF-25: Dependabot semanal para módulos Go e ações do GitHub. Ações fixadas por resumo SHA do commit.
- RF-26: o CI não tem segredo da VPS. Os fluxos usam o mínimo de permissões (`contents: read`; `contents: write` só no de release).
- RF-27: `gitleaks` no CI para detectar segredo commitado, sobre todos os commits do PR e, no `main`, sobre o histórico completo.
- RF-28: nenhum fluxo usa os gatilhos `pull_request_target`, `workflow_run`, `issue_comment` nem `issues`. Os fluxos de PR usam `pull_request`. Para PR de fork, o próprio GitHub roda esse gatilho sem segredo e com token só de leitura; para PR de ramo do próprio repositório, quem garante o mesmo são a RF-26 e a RF-29.
- RF-29: nenhum segredo fica disponível a PR de fork. Os fluxos não usam segredo cadastrado no repositório, só o `GITHUB_TOKEN` automático; o `release.yml`, único com permissão de escrita, só dispara por tag `v*`, nunca por PR. No repositório, o token padrão dos fluxos é só de leitura, os fluxos não aprovam PR e fluxo disparado por colaborador externo só roda com aprovação.
- RF-30: a saída dos fluxos é pública. Nenhum passo imprime variável de ambiente, configuração ou dado que não seja dos blocos de documentação.
- RF-31: nenhum passo `run:` interpola `${{ github.event.* }}` nem `${{ github.head_ref }}`, que carregam texto controlado por terceiros (título e corpo de PR, nome de ramo). Quando o valor é necessário, entra por `env:` e o script usa a variável entre aspas.

### Não funcionais
- RNF-01: o nível rápido termina em menos de 30 segundos para uma mudança em um pacote.
- RNF-02: o nível completo termina em menos de 5 minutos na máquina de desenvolvimento e em menos de 10 minutos no CI.
- RNF-03: os testes são determinísticos: relógio e aleatoriedade injetados; nenhum `sleep` para esperar condição (usa-se espera com condição e tempo limite).

## Comportamento

### Implementação esperada

- `scripts/verify.sh quick|full [--e2e] [-- alvos]`, exposto pelo `Makefile` como `verify-quick` e `verify-full`.
- A lista de pacotes afetados vem de `git diff --name-only` contra o `merge-base`, mapeada para pacotes Go, mais os dependentes obtidos por `go list`.
- Mudança só em arquivos não Go (specs, docs) faz o rápido rodar apenas os passos aplicáveis e informar que não havia código alterado.

### Risco conhecido

Os executores do GitHub Actions precisam do módulo WireGuard do kernel para os testes de rede simulada. Se não estiver disponível, a tarefa de CI adota a implementação em espaço de usuário (`wireguard-go`) apenas no CI e registra a diferença nesta spec.

### Casos de erro

| Situação | Comportamento |
|---|---|
| Fora de um repositório Git ou sem `main` | O rápido roda sobre todos os pacotes e avisa |
| Ferramenta ausente (`golangci-lint`, `shellcheck`) | Passo falha com a instrução `make tools` |
| Sem `sudo` sem senha | Rede simulada: falha no completo, pulado no rápido |
| Namespace sobrando de execução anterior | O utilitário remove os namespaces com o prefixo `cxt-` antes de começar |

## Interfaces e contratos

- Comandos `make verify-quick`, `make verify-full`, `make tools`, `make build`, `make lint`, `make fmt` são contrato com os agentes (constam no AGENTS.md).
- Arquivos: `Makefile`, `scripts/verify.sh`, `.golangci.yml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/dependabot.yml`.

## Dados

Não se aplica. Os testes usam apenas dados fictícios (spec 002).

## Critérios de aceite
- [ ] `make verify-quick` em um ramo com mudança em um pacote roda só esse pacote e seus dependentes, e imprime o resumo.
- [ ] `make verify-quick` com um teste falhando roda os demais passos e sai com código diferente de zero.
- [ ] `make verify-full` para na primeira falha.
- [ ] `make verify-full ARGS=--e2e` roda os testes de ponta a ponta.
- [ ] A cobertura abaixo de 80% em um pacote da lista faz o completo falhar.
- [ ] O CI roda em PR e bloqueia o merge quando vermelho.
- [ ] Uma tag `v0.0.1` de teste produz Release com binário e `SHA256SUMS`.
- [ ] O hook de pre-commit impede um commit que acrescenta uma chave privada de teste, e o commit sem ela passa.
- [ ] `grep -rnwE 'pull_request_target|workflow_run|issue_comment|issues' .github/workflows/` não acha nada.
- [ ] `grep -rnE '\$\{\{[^}]*github\.(event\.|head_ref)' .github/workflows/` só acha linhas de atribuição dentro de um bloco `env:`.
- [ ] `grep -rn 'secrets\.' .github/workflows/` só acha `secrets.GITHUB_TOKEN`.

## Fora de escopo
- Testes com navegador real.
- Testes contra RouterOS real ou emulado no CI (a validação do script é feita no piloto; spec 005).
- Testes de carga além dos limites da spec 000.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0009 — Merge automático por agentes com portão de fase](decisions/0009-merge-automatico-por-agentes.md)
- [0011 — Repositório público no GitHub, sem licença de uso](decisions/0011-repositorio-publico-no-github.md)
