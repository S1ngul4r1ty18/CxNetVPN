# Plano de implementação

Cada fase entrega algo utilizável e termina em um **portão de fase**: o arquiteto roda a verificação completa, escreve o relatório e aguarda o aceite do humano antes de criar as tarefas da fase seguinte ([spec 002](002-organizacao-do-trabalho.md)).

As tarefas da Fase 0 já estão em `./tasks/`. As das fases seguintes são criadas pelo arquiteto quando a fase anterior for aceita.

## Visão geral

| Fase | Entrega | Depende de |
|---|---|---|
| F0 — Fundação | Repositório, ferramentas, esqueleto, verificação em dois níveis, CI, specs 003 a 010 aprovadas | — |
| F1 — Núcleo | Rede e painel funcionando separadamente, cada um com seus testes | F0 |
| F2 — Integração | Site, pessoa e dispositivo de ponta a ponta em rede simulada | F1 |
| F3 — Monitoramento | Conectados, histórico, alertas, teste de alcance, auditoria completa | F2 |
| F4 — Operação | Provisionamento, HTTPS, deploy, backup e restauração, saúde, primeira versão | F3 |
| F5 — Piloto | Hub real com 2 a 3 sites e as primeiras pessoas | F4 |
| F6 — Expansão | Demais sites, ensaio de reconstrução, encerramento dos servidores VPN antigos | F5 |

## F0 — Fundação

**Objetivo:** ter o terreno pronto para trabalho em paralelo: repositório, ferramentas, esqueleto do projeto, verificação e CI funcionando sobre um programa mínimo.

**Specs:** [001](001-arquitetura.md), [002](002-organizacao-do-trabalho.md), [011](011-verificacao-e-ci.md).

**Dependências:** nenhuma. Precisa do humano para criar o repositório no GitHub (público; [ADR 0011](decisions/0011-repositorio-publico-no-github.md)) e autenticar o `gh`.

**Frentes:**

| Ordem | Frente | Papel | Paralelo com |
|---|---|---|---|
| 1 | Ferramentas locais (Go, WireGuard, lint) — task 001 | infra | task 002 |
| 1 | Repositório Git e GitHub — task 002 | infra | task 001 |
| 2 | Módulo Go e contratos de `internal/core/` — task 003 | arquiteto | task 009 |
| 2 | ADRs 0011 (repositório público) e 0012 (modelos por papel) e ajuste das specs — task 009 | arquiteto | 003, 004, 006, 007. Não é paralela com a 005 e a 008: elas implementam requisitos da spec 011 alterados aqui (RF-21; RF-27 a RF-31) e receberam nota |
| 3 | Programa mínimo e configuração — task 004 | implementador-painel | 005, 006, 007 |
| 3 | Makefile, `scripts/verify.sh` e hook de pre-commit (`gitleaks` + nível rápido) — task 005 | infra | 004, 006, 007 |
| 3 | Banco: abertura, executor de migrations, esquema inicial — task 006 | implementador-painel | 005, 007 (sequencial com 004 se tocar os mesmos arquivos) |
| 3 | Utilitário de rede simulada — task 007 | implementador-rede | 004, 005, 006 |
| 4 | GitHub Actions — task 008 | infra | — |

**Critério de saída:**
- [ ] `make verify-quick` e `make verify-full` rodam e imprimem o resumo.
- [ ] O CI roda o completo em um PR e bloqueia merge quando vermelho.
- [ ] `bin/cxnetvpn version` funciona.
- [ ] Um teste de rede simulada estabelece um túnel WireGuard entre dois namespaces.
- [ ] O hook de pre-commit impede um commit com segredo (spec 011, RF-21).
- [ ] O humano leu e aprovou as specs 003 a 010 (passam a `aprovada` no INDEX).

## F1 — Núcleo

**Objetivo:** construir as duas metades do sistema de forma independente, cada uma verificável sozinha.

**Specs:** [003](003-hub-wireguard-e-enderecamento.md), [004](004-firewall-e-permissoes.md), [005](005-sites-e-script-routeros.md), [006](006-pessoas-equipes-e-dispositivos.md), [007](007-painel-e-autenticacao.md), [009](009-cli-e-bootstrap.md).

**Dependências:** F0.

**Frentes em paralelo:**

| Frente | Papel | Conteúdo |
|---|---|---|
| A — Rede | implementador-rede | Alocador de endereços e conflitos; controle do WireGuard; geração e carga do firewall; resolução de permissões; estado desejado e reconciliador; geração do script RouterOS e da configuração de dispositivo (com arquivos de referência) |
| B — Painel | implementador-painel | Repositórios do banco para todas as entidades; senhas, TOTP, sessões, limite de tentativas; servidor web com cabeçalhos, CSRF, registro de rotas com papel; telas de entrar, primeiro login e minha conta; CLI `init`, `admin`, `allowlist` |
| C — Infra | infra | `config.example.toml`; esqueleto de `deploy/` (o hook de pre-commit foi antecipado para a F0) |

Dentro da frente A, alocador → estado desejado → reconciliador é sequencial; firewall, script RouterOS e configuração de dispositivo são paralelos entre si. Dentro da frente B, as migrations são sequenciais.

**Critério de saída:**
- [ ] Cobertura mínima atingida nos pacotes da spec 011.
- [ ] Rede simulada: a partir de um estado desejado montado em teste, o hub aplica pares, rotas e firewall, e os casos de permissão da spec 004 passam.
- [ ] Painel: primeiro login completo, com TOTP, em teste de ponta a ponta; todos os testes de autorização e CSRF da spec 007 passam.
- [ ] `cxnetvpn init` cria um hub utilizável em rede simulada.

## F2 — Integração

**Objetivo:** ligar painel e rede: o que se cadastra na tela vira túnel e permissão.

**Specs:** [003](003-hub-wireguard-e-enderecamento.md), [004](004-firewall-e-permissoes.md), [005](005-sites-e-script-routeros.md), [006](006-pessoas-equipes-e-dispositivos.md), [007](007-painel-e-autenticacao.md).

**Dependências:** F1 (frentes A e B).

**Frentes:**

| Ordem | Frente | Papel |
|---|---|---|
| 1 | Ligação do reconciliador ao banco e ao serviço (`serve`) | implementador-rede com implementador-painel, sequencial |
| 2 | Telas de sites, redes, equipamentos, grupos e geração de script | implementador-painel, paralelo com a linha abaixo |
| 2 | Telas de equipes, pessoas, dispositivos, configuração e QR | implementador-painel (segundo agente), paralelo com a linha acima, desde que sem migration concorrente |
| 2 | Telas de lista de IPs e explicação de permissão | implementador-painel |
| 3 | Testes de ponta a ponta do fluxo completo em rede simulada | implementador-rede |

**Critério de saída:**
- [ ] Teste de ponta a ponta: criar site → "colar" os parâmetros do script em um site simulado → criar pessoa e dispositivo → o dispositivo alcança o equipamento do site permitido e não alcança o de outro.
- [ ] Revogar, suspender e vencer validade tiram o acesso nos tempos das specs.
- [ ] O humano usa o painel localmente e aceita as telas.

## F3 — Monitoramento

**Objetivo:** saber o que está conectado, avisar quedas, guardar histórico e auditar.

**Specs:** [008](008-monitoramento-alertas-e-historico.md).

**Dependências:** F2. Precisa do humano para criar o bot e o grupo do Telegram (só para o teste real; os testes automatizados usam um Telegram simulado).

**Frentes em paralelo:**

| Frente | Papel |
|---|---|
| Monitor de túneis e gravação de conexões | implementador-rede |
| Teste de alcance | implementador-rede |
| Fila e envio de alertas; regras de alerta | implementador-painel |
| Telas de conectados, histórico, alertas, auditoria, manutenção de site, painel inicial | implementador-painel |
| Rotina de retenção | implementador-painel |

**Critério de saída:**
- [ ] Todos os critérios de aceite da spec 008 passam.
- [ ] Uma mensagem real chega ao grupo do Telegram do NOC em um teste manual.

## F4 — Operação

**Objetivo:** tornar o sistema instalável, atualizável e recuperável.

**Specs:** [007](007-painel-e-autenticacao.md) (HTTPS), [009](009-cli-e-bootstrap.md), [010](010-operacao-vps-deploy-e-backup.md).

**Dependências:** F3.

**Frentes em paralelo:**

| Frente | Papel |
|---|---|
| `provision.sh`, unidades systemd, regras mínimas de inicialização | infra |
| HTTPS nos dois modos e autoridade interna | implementador-painel |
| Backup, restauração e registro de busca | implementador-painel |
| `/healthz` | implementador-painel |
| `deploy.sh` com volta automática | infra |
| Documentação de operação (`docs/operacao/`) e de uso | infra e cada dono |
| Fluxo de release e primeira tag `v0.1.0` | infra |

**Critério de saída:**
- [ ] Todos os critérios de aceite automatizáveis da spec 010 passam.
- [ ] `provision.sh` + `init` + `serve` sobem um hub completo em um container Ubuntu 24.04 ou em rede simulada.
- [ ] Release `v0.1.0` publicada com binário e somas.

## F5 — Piloto

**Objetivo:** hub real em produção com 2 a 3 sites e as primeiras pessoas.

**Specs:** todas.

**Dependências:** F4. Precisa do humano para: criar a conta e a VPS na Oracle; informar os IPs autorizados; indicar o servidor que busca o backup; guardar a chave de leitura do backup; levantar as redes de gerência dos sites-piloto; colar os scripts nos Mikrotiks; cadastrar o `/healthz` no monitoramento do NOC.

**Frentes (sequenciais; cada comando na VPS com confirmação do humano):**

1. Criar a VPS conforme `docs/operacao/criar-vps.md` (humano).
2. Provisionar e implantar `v0.1.0` (infra, com confirmação).
3. `cxnetvpn init`, primeiro login, lista de IPs (humano).
4. Configurar backup e a busca pelo servidor do provedor; conferir a primeira busca.
5. Cadastrar e conectar os sites-piloto; validar o script RouterOS em equipamento real e ajustar os arquivos de referência se preciso.
6. Cadastrar equipes, pessoas e dispositivos; validar permissões com a consultoria.
7. Simular a queda de um site e conferir o alerta.
8. Rever as ADRs provisórias: [0004](decisions/0004-enderecamento-rota-direta-ou-traducao.md) (endereçamento) e [0007](decisions/0007-endereco-publico-do-hub.md) (domínio).

**Critério de saída:**
- [ ] Os quatro critérios de aceite da [spec 000](000-visao-geral.md) atendidos.
- [ ] Sete dias de piloto sem intervenção manual no hub.
- [ ] ADRs 0004 e 0007 revistas: confirmadas como aceitas ou substituídas.

## F6 — Expansão

**Objetivo:** conectar os demais sites e aposentar os servidores VPN por cidade.

**Dependências:** F5 e a decisão sobre o endereço público do hub (ADR 0007).

**Frentes:**

- Conectar os sites em lotes de até 10, conferindo alcance a cada lote (humano, com roteiro).
- Ensaio de reconstrução do hub cronometrado (infra, com confirmação).
- Ajustes vindos do uso real, como tarefas normais.
- Desativar os servidores VPN antigos, depois de 30 dias de uso estável (humano).

**Critério de saída:**
- [ ] Todos os sites previstos conectados.
- [ ] Ensaio de reconstrução concluído em até 1 hora e anotado.
- [ ] Versão `v1.0.0` publicada.
