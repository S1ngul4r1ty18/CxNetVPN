# 0012 — Modelos por papel e limite de agentes simultâneos

Status: aceita
Data: 2026-12-24

## Contexto

O projeto é implementado por agentes no Claude Code, em cinco papéis (ADR 0001, [spec 002](../002-organizacao-do-trabalho.md)). Faltava definir qual modelo executa cada papel e quantos agentes podem trabalhar ao mesmo tempo.

Em 2026-12-24, o responsável definiu: **"pode usar o fable para ser o orquestrador e revisor e os opus 5.6 para desenvolver; até 10 agents"**.

## Decisão

| Quem | Modelo | `model:` em `.claude/agents/` |
|---|---|---|
| Sessão principal (orquestra: distribui tarefas, acompanha PRs) | Claude Fable | não se aplica |
| arquiteto | Claude Fable | `fable` |
| revisor | Claude Fable | `fable` |
| implementador-rede | Claude Opus 5.6 | `opus` |
| implementador-painel | Claude Opus 5.6 | `opus` |
| infra | Claude Opus 5.6 | `opus` |

- No máximo **10 sub-agentes em execução ao mesmo tempo**, somados todos os papéis. A sessão principal não entra na conta.
- O limite é teto, não meta: as regras de paralelismo da spec 002 (propriedade de pastas, tarefas sequenciais) continuam decidindo quantos agentes cabem em cada momento.

Dois pontos são interpretação de quem registrou, não fala literal do responsável:

- **Arquiteto no Fable.** O responsável falou em "orquestrador e revisor". O papel de arquiteto guarda specs e decisões, cria as tarefas de cada fase e escreve o relatório do portão: é trabalho de orquestração, e por isso ficou no mesmo modelo.
- **A sessão principal fora da conta de 10.** "Agents" foi lido como os sub-agentes que a sessão principal lança.

A infra entra em "desenvolver" porque escreve scripts, fluxos de CI e provisionamento.

## Alternativas consideradas

Não foram discutidas com o responsável; ficam registradas para quem for rever a decisão.

- **Um único modelo em todos os papéis:** mais simples de configurar, mas o revisor leria o código com o mesmo modelo que o escreveu.
- **Arquiteto no Opus 5.6:** leitura mais literal da fala. Deixaria specs, ADRs e o contrato de `internal/core/` em modelo diferente do que orquestra e revisa contra essas mesmas specs.
- **Sem limite fixo de agentes:** o paralelismo seria limitado só pela divisão de arquivos. O responsável fixou o teto.

## Consequências

- O parecer do revisor, condição de merge da [ADR 0009](0009-merge-automatico-por-agentes.md), é dado por um modelo diferente do que escreveu o código.
- O frontmatter de cada arquivo de `.claude/agents/` declara o `model:`. Um sub-agente lançado sem modelo explícito usa o do seu papel; ninguém troca o modelo de um papel ao lançar o agente.
- `opus` e `fable` são apelidos que o Claude Code resolve para a versão corrente de cada família. A decisão nomeia o Opus 5.6; a versão do Fable não foi especificada. Mudança de versão por trás do apelido não reabre esta ADR; trocar a família de modelo de um papel, sim.
- Uma fase com mais de 10 tarefas prontas ao mesmo tempo avança em levas.
- **Gatilho para rever:** um modelo deixar de estar disponível; relatórios de fase apontarem defeito que passou pelo revisor (mesmo gatilho da ADR 0009); o responsável mudar o teto ou a divisão.
