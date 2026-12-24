# 002 — Organização do trabalho

Status: aprovada
Depende de: 000, 001

## Contexto

O CxNetVPN é dirigido por uma pessoa e implementado por agentes de IA no Claude Code. Esta spec define os papéis, quem pode alterar o quê, como o trabalho flui e quando um agente precisa parar e perguntar. O objetivo é permitir trabalho em paralelo sem conflito e sem reabrir decisões.

## Papéis

| Papel | Responsabilidade | Pastas de propriedade | Skills a invocar |
|---|---|---|---|
| **arquiteto** | Guarda specs e decisões; mantém o contrato entre rede e painel; cria as tarefas de cada fase; produz o relatório de fim de fase | `specs/`, `AGENTS.md`, `CLAUDE.md`, `.claude/agents/`, `internal/core/`, `go.mod`, `go.sum`, `tasks/` (criação) | `interview-to-specs`, `backend-architect`, `senior-dev` |
| **implementador-rede** | WireGuard, endereçamento, firewall, reconciliação, script RouterOS, configuração de dispositivo, monitor de túneis, teste de alcance | `internal/ipam/`, `internal/wg/`, `internal/firewall/`, `internal/reconcile/`, `internal/routeros/`, `internal/clientconf/`, `internal/monitor/`, `internal/netcheck/`, `test/netns/`, `docs/rede/` | `senior-dev`, `security-expert`, `testing-pro` |
| **implementador-painel** | Programa principal e CLI, configuração, banco e migrations, login, telas, alertas, auditoria, backup | `cmd/cxnetvpn/`, `internal/config/`, `internal/store/`, `internal/auth/`, `internal/web/`, `internal/alert/`, `internal/audit/`, `internal/backup/`, `database/sqlite/`, `docs/painel/` | `security-expert`, `database-pro`, `senior-dev`, `testing-pro`, `modern-design`, `ui-elements`, `modal-master`, `responsive-layout` |
| **infra** | Verificação, CI, provisionamento, deploy, unidade systemd, documentação de operação | `.github/`, `scripts/`, `deploy/`, `Makefile`, `.golangci.yml`, `.gitignore`, `config.example.toml`, `docs/operacao/` | `testing-pro`, `observability`, `security-expert` |
| **revisor** | Revisa cada PR quanto a correção, testes, aderência à spec e segurança; não é dono de pastas | nenhuma (pode criar tarefas em `tasks/`) | `senior-dev`, `security-expert`, `testing-pro`, `code-review` |

Regras de propriedade:

- Um agente só altera pastas do seu papel **e** arquivos listados na tarefa. Se precisar de algo fora disso, cria uma tarefa para o dono.
- **`specs/` e ADRs:** só o arquiteto altera. Os demais propõem a mudança por tarefa, descrevendo o fato novo.
- **`internal/core/`:** só o arquiteto altera. Mudança de interface entre rede e painel é sempre uma tarefa própria, concluída antes das tarefas que dependem dela.
- **`go.mod` / `go.sum`:** qualquer papel pode acrescentar uma dependência que já conste na tabela de stack da spec 001. Dependência nova exige aprovação do arquiteto.
- **Migrations (`database/sqlite/`):** só o implementador-painel; uma migration por tarefa; tarefas com migration nunca rodam em paralelo entre si.
- **`CHANGELOG.md`:** todos acrescentam uma linha em `## [Não lançado]`. Conflito se resolve por rebase.
- **`docs/`:** cada papel documenta o que é seu, na sua subpasta.

As skills instaladas são voltadas a Node e Python. Os agentes aproveitam os princípios e adaptam os exemplos para Go.

## Fluxo das tarefas

`./tasks/` fica fora do Git, na raiz do checkout principal, e é compartilhada por todos os worktrees.

1. O arquiteto cria as tarefas da fase ao abri-la, com dependências, papel e arquivos permitidos. Problemas encontrados por inspeção viram nova tarefa (qualquer papel pode criar).
2. Antes de começar, o agente marca a tarefa como `em-andamento` e preenche `responsavel`. Ninguém pega tarefa `em-andamento` nem tarefa com dependência pendente.
3. O agente trabalha em ramo `task/nnn-slug`, em worktree próprio em `.worktrees/nnn-slug`.
4. Ao terminar, roda `make verify-quick`, depois `make verify-full`, e abre o PR. A tarefa passa a `em-revisao`.
5. O revisor analisa o PR e registra o parecer em comentário: `APROVADO` ou `MUDANÇAS NECESSÁRIAS` com a lista.
6. Com CI verde e `APROVADO`, o autor faz squash merge com mensagem que cita o ID (`feat(rede): ... (task 012)`), remove o ramo, o worktree e o arquivo da tarefa.
7. Tarefa descartada também é removida. Se o descarte representar uma decisão, vira ADR.

## Git e PR

- **Modelo:** trunk-based. `main` sempre íntegro; ramos curtos por tarefa.
- **Commits:** Conventional Commits em português, escopo = área (`rede`, `painel`, `infra`, `specs`). Exemplo: `fix(painel): bloqueia sessão após troca de senha (task 031)`.
- **PR:** um por tarefa, pequeno. Descrição com o que mudou, como foi testado e qual nível de verificação rodou.
- **Merge:** squash. Feito pelo próprio autor quando o CI está verde e o revisor aprovou (ADR 0009). A conta do GitHub é única, então a aprovação do revisor é um comentário, não uma aprovação formal do GitHub.
- **Conflitos:** resolvidos por rebase sobre `main` pelo autor da tarefa. Conflito em arquivo de outro papel: parar e criar tarefa para o dono.
- **Proibido:** `push --force` em `main`, reescrever histórico publicado, pular hooks (`--no-verify`), fazer merge com CI vermelho.

## Portão de fase

Ao concluir todas as tarefas de uma fase do [PLAN](PLAN.md), o arquiteto:

1. roda `make verify-full ARGS=--e2e` no `main`;
2. escreve o relatório da fase: o que entrou, critério de saída atendido ou não, riscos e pendências;
3. **para e aguarda a revisão do humano.** As tarefas da fase seguinte só são criadas depois do aceite.

## Paralelismo

- Rede e painel avançam em paralelo dentro de uma fase, porque só se tocam em `internal/core/`.
- Infra avança em paralelo com ambos.
- São estritamente sequenciais: mudanças em `internal/core/`; migrations; tarefas que alteram o mesmo arquivo; a integração de uma fase (depende das frentes dela).
- O [PLAN](PLAN.md) indica, por fase, quais frentes rodam em paralelo.

## Definition of Done

Uma tarefa está concluída quando todos os itens forem verdadeiros:

- o código está implementado;
- os testes do nível acordado foram escritos e estão passando;
- `gofmt`, `go vet` e `golangci-lint` estão limpos;
- a spec e os contratos estão atualizados, se mudaram (pelo arquiteto);
- a documentação em `./docs/` está atualizada, quando aplicável;
- o `CHANGELOG.md` recebeu o resumo compactado da entrega;
- o CI está verde e o revisor registrou `APROVADO`;
- o agente informou qual nível de verificação rodou e o resultado;
- o arquivo da tarefa foi removido.

## Escalonamento para o humano

O agente **para e pergunta** quando:

- a spec conflita com a tarefa, com outra spec ou com a realidade encontrada;
- seria preciso mudar uma ADR aceita, ou uma ADR provisória atingiu o gatilho de revisão;
- vai executar qualquer comando na VPS de produção (confirmação a cada execução; ADR 0010);
- algo envolve os Mikrotiks reais (agentes nunca executam; entregam script e instrução);
- precisa de segredo, credencial, conta ou acesso que não tem;
- a ação é irreversível: apagar dados, reescrever histórico do Git, trocar a chave do hub;
- a solução exige serviço pago;
- a mudança enfraqueceria um controle de segurança (negar por padrão, TOTP, lista de IPs, chaves não guardadas, cifragem do backup);
- o revisor e o autor discordam após duas rodadas.

Fora desses casos, o agente decide, registra o que decidiu no PR e segue.

## Dados reais

Endereços IP públicos, nomes de sites, chaves e qualquer dado da rede do provedor nunca entram no Git, em testes, exemplos ou mensagens de commit. Testes e exemplos usam os blocos de documentação (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) e nomes fictícios.

## Idioma

Specs, documentação, commits, PRs e interface em português do Brasil. Identificadores no código (pacotes, tipos, funções, colunas do banco) em inglês. Comentários de código em português.

## Critérios de aceite
- [ ] Existe um arquivo em `.claude/agents/` para cada papel, coerente com esta tabela.
- [ ] Nenhum PR mesclado altera pastas fora do papel do autor sem tarefa que o autorize.
- [ ] Cada fase encerrada tem relatório e aceite do humano.

## Fora de escopo
- Outras ferramentas de agente além do Claude Code.
- Processo de contribuição externa.

## Decisões relacionadas
- [0009 — Merge automático por agentes com portão de fase](decisions/0009-merge-automatico-por-agentes.md)
- [0010 — Agentes na VPS só com confirmação](decisions/0010-agentes-na-vps-com-confirmacao.md)
