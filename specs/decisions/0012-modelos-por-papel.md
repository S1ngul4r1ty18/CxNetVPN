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
| implementador-rede | Claude Opus 5.6 | `claude-opus-5-6` |
| implementador-painel | Claude Opus 5.6 | `claude-opus-5-6` |
| infra | Claude Opus 5.6 | `claude-opus-5-6` |

- No máximo **10 sub-agentes em execução ao mesmo tempo**, somados todos os papéis. A sessão principal não entra na conta.
- O limite é teto, não meta: as regras de paralelismo da spec 002 (propriedade de pastas, tarefas sequenciais) continuam decidindo quantos agentes cabem em cada momento.

### O que é fala do responsável e o que é leitura

A fala literal é a citada no contexto. Três pontos da tabela são leitura de quem registrou. O responsável confirmou os três em 2026-12-24:

- **Arquiteto no Fable.** O responsável falou em "orquestrador e revisor". O papel de arquiteto guarda specs e decisões, cria as tarefas de cada fase e escreve o relatório do portão: é trabalho de orquestração, e por isso ficou no mesmo modelo.
- **Infra conta como desenvolvimento, no Opus 5.6.** Ela escreve scripts, fluxos de CI e provisionamento.
- **O teto de 10 conta só os sub-agentes.** "Agents" foi lido como os sub-agentes que a sessão principal lança; a sessão principal fica fora da conta.

### Versão dos modelos

- **Opus:** o responsável nomeou a versão, 5.6. Por isso o frontmatter dos três papéis de desenvolvimento usa o identificador completo `claude-opus-5-6`, e não o apelido `opus`, que acompanharia a versão corrente da família. Trocar a versão do Opus é decisão nova do responsável.
- **Fable:** o responsável não nomeou versão. O frontmatter usa o apelido `fable`, que o Claude Code resolve para a versão corrente da família.

## Alternativas consideradas

Não foram discutidas com o responsável; ficam registradas para quem for rever a decisão.

- **Um único modelo em todos os papéis:** mais simples de configurar, mas o revisor leria o código com o mesmo modelo que o escreveu.
- **Arquiteto no Opus 5.6:** leitura mais literal da fala. Deixaria specs, ADRs e o contrato de `internal/core/` em modelo diferente do que orquestra e revisa contra essas mesmas specs. Em troca, daria aos PRs do arquiteto um revisor de modelo diferente.
- **Sem limite fixo de agentes:** o paralelismo seria limitado só pela divisão de arquivos. O responsável fixou o teto.

## Consequências

- **Independência do revisor, onde existe:** nos PRs do implementador-rede, do implementador-painel e da infra, o parecer que condiciona o merge ([ADR 0009](0009-merge-automatico-por-agentes.md)) vem de um modelo diferente do que escreveu o código.
- **Onde não existe (limite conhecido):** nos PRs do arquiteto (specs, ADRs, `internal/core/`, `go.mod`), autor e revisor rodam no Claude Fable. O que os separa é só o contexto: são agentes distintos, cada um com o seu. Vale para esses PRs a ressalva da alternativa "um único modelo". O PR que criou esta ADR é um exemplo.
- O frontmatter de cada arquivo de `.claude/agents/` declara o `model:`. Um sub-agente lançado sem modelo explícito usa o do seu papel; ninguém troca o modelo de um papel ao lançar o agente.
- Uma fase com mais de 10 tarefas prontas ao mesmo tempo avança em levas.
- **Gatilho para rever:** um modelo deixar de estar disponível; relatórios de fase apontarem defeito que passou pelo revisor (mesmo gatilho da ADR 0009), em especial em PR do arquiteto; o responsável mudar o teto, a divisão ou a versão.
