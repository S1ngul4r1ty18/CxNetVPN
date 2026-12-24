# Índice das especificações

As specs vão da mais geral para a mais detalhada. Carregue sob demanda apenas as que a tarefa cita.

| Arquivo | Título | Escopo | Depende de | Status |
|---|---|---|---|---|
| [000-visao-geral.md](000-visao-geral.md) | Visão geral | Problema, usuários, objetivos, MVP, fora de escopo, restrições, requisitos não funcionais | — | aprovada |
| [001-arquitetura.md](001-arquitetura.md) | Arquitetura | Componentes, pacotes, dados, integrações, stack, qualidade e operação, ameaças | 000 | aprovada |
| [002-organizacao-do-trabalho.md](002-organizacao-do-trabalho.md) | Organização do trabalho | Papéis, propriedade de pastas, fluxo de tarefas, Git, Definition of Done, escalonamento | 000, 001 | aprovada |
| [003-hub-wireguard-e-enderecamento.md](003-hub-wireguard-e-enderecamento.md) | Hub WireGuard e endereçamento | Interface do hub, plano de endereços, modos direto e traduzido, reconciliador | 000, 001 | rascunho |
| [004-firewall-e-permissoes.md](004-firewall-e-permissoes.md) | Firewall e permissões | Modelo equipe → grupo de sites, regras nftables, proteção do hub, revogação | 001, 003 | rascunho |
| [005-sites-e-script-routeros.md](005-sites-e-script-routeros.md) | Sites e script RouterOS | Cadastro de sites, redes, equipamentos, grupos; geração do script | 001, 003, 004 | rascunho |
| [006-pessoas-equipes-e-dispositivos.md](006-pessoas-equipes-e-dispositivos.md) | Pessoas, equipes e dispositivos | Cadastro, validade, dispositivos, configuração e QR | 001, 003, 004 | rascunho |
| [007-painel-e-autenticacao.md](007-painel-e-autenticacao.md) | Painel e autenticação | HTTPS, lista de IPs, login com TOTP, sessões, papéis, proteções web, telas | 001, 004, 006 | rascunho |
| [008-monitoramento-alertas-e-historico.md](008-monitoramento-alertas-e-historico.md) | Monitoramento, alertas, histórico e auditoria | Estado dos túneis, histórico, alertas no Telegram, teste de alcance, auditoria, retenção, logs | 001, 003, 005, 006 | rascunho |
| [009-cli-e-bootstrap.md](009-cli-e-bootstrap.md) | CLI e bootstrap | Comandos na VPS, primeiro Admin, recuperação | 001, 007 | rascunho |
| [010-operacao-vps-deploy-e-backup.md](010-operacao-vps-deploy-e-backup.md) | Operação: VPS, deploy e backup | Provisionamento, segredos, deploy, backup, reconstrução, saúde, versões | 001, 003, 004, 009 | rascunho |
| [011-verificacao-e-ci.md](011-verificacao-e-ci.md) | Verificação e CI | Níveis rápido e completo, cobertura, rede simulada, GitHub Actions | 001, 002 | aprovada |

Status: `rascunho` (escrita, aguardando aprovação do humano), `aprovada`, `substituída por nnn`.

As specs 003 a 010 detalham decisões já confirmadas na entrevista, mas o detalhamento ainda não foi lido pelo humano. A aprovação delas faz parte do critério de saída da Fase 0 do [PLAN](PLAN.md).

## Outros documentos

- [PLAN.md](PLAN.md): fases de implementação.
- [decisions/HISTORY.md](decisions/HISTORY.md): índice das decisões (ADRs).
- [../database/sqlite/README.md](../database/sqlite/README.md): esquema do banco e regras de migration.
