# 0009 — Merge automático por agentes com portão de fase

Status: aceita
Data: 2026-12-24

## Contexto

O projeto tem uma pessoa dirigindo e vários agentes implementando em paralelo. É preciso decidir quem autoriza a entrada de cada mudança no ramo principal.

## Decisão

- Cada tarefa vira um PR pequeno, em ramo e worktree próprios.
- **O próprio agente autor faz o merge** (squash) quando o CI está verde **e** o agente revisor registrou `APROVADO` em comentário no PR.
- **O humano revisa ao final de cada fase do PLAN** (portão de fase): o arquiteto roda a verificação completa, entrega o relatório e para. A fase seguinte só começa com o aceite.
- Os casos de escalonamento da spec 002 continuam exigindo o humano na hora, independentemente desta regra.

A recomendação técnica era o humano aprovar cada PR. O responsável preferiu o merge automático, com revisão por fase.

## Alternativas consideradas

- **Humano aprova cada PR:** máximo controle, mas o humano vira gargalo de agentes em paralelo.
- **Commit direto no principal, sem PR:** só funciona com agente único e perde a revisão independente.

## Consequências

- **Risco aceito:** código que controla acesso à rede entra no `main` sem leitura humana imediata. Mitigações: revisor com foco em segurança e na aderência à spec; CI sempre no nível completo, com rede simulada; cobertura mínima nos pacotes centrais; nada chega à VPS sem um deploy que o humano confirma (ADR 0010); portão de fase antes de cada avanço.
- Como a conta do GitHub é única, a aprovação do revisor é um comentário, não uma aprovação formal. A regra "CI verde para mesclar" é imposta pela proteção do ramo; a regra do parecer do revisor é imposta pelo processo.
- O `main` pode conter, entre dois portões, mudanças ainda não vistas pelo humano. Por isso, versões só são marcadas (tag) depois de um portão aceito.
- Gatilho para rever: defeito de segurança ou de permissão que tenha passado por revisor e CI, ou relatórios de fase grandes demais para revisar.
