# 009 — CLI e bootstrap

Status: rascunho
Depende de: 001, 007

## Contexto

O mesmo binário `cxnetvpn` serve o painel e oferece comandos de administração executados na VPS, por SSH, como root. A CLI existe para três coisas: criar o primeiro Admin, recuperar o acesso quando o painel não resolve, e operar backup e restauração.

## Requisitos

- RF-01: `cxnetvpn serve` — inicia o serviço (painel, reconciliador, monitor, alertas). É o que a unidade systemd executa.
- RF-02: `cxnetvpn init` — primeira execução, interativa: confere pré-requisitos (encaminhamento IPv4, `nft`, permissões), gera `hub.key`, `app.key` e a autoridade certificadora interna, aplica as migrations, pede o primeiro IP autorizado e cria o primeiro Admin. Recusa rodar se o banco já tiver um Admin.
- RF-03: `cxnetvpn admin create --email --name` — cria uma pessoa com papel Admin e imprime a senha provisória de uso único (24 horas).
- RF-04: `cxnetvpn admin reset --email` — gera nova senha provisória e exige novo cadastro de TOTP; encerra as sessões da pessoa.
- RF-05: `cxnetvpn allowlist list | add <ip-ou-bloco> [--note] | remove <ip-ou-bloco>` — edita a lista de IPs autorizados sem as travas do painel (é o caminho de recuperação).
- RF-06: `cxnetvpn status` — resumo: versão, interface, pares conectados por tipo, última reconciliação, último backup gerado e buscado, alertas pendentes.
- RF-07: `cxnetvpn apply` — força um ciclo de reconciliação e mostra o resumo do que mudou. `--dry-run` mostra a diferença sem aplicar.
- RF-08: `cxnetvpn backup create [--out]` e `cxnetvpn backup restore <arquivo> --identity <chave age>` — conforme a spec 010.
- RF-09: `cxnetvpn ca export` — imprime o certificado (público) da autoridade interna.
- RF-10: `cxnetvpn migrate [--status]` — aplica ou lista migrations. O `serve` aplica migrations pendentes ao iniciar, depois de copiar o banco.
- RF-11: `cxnetvpn version` — versão, commit e data de build.
- RF-12: comandos que alteram estado gravam auditoria com autor `cli` e o usuário do sistema que executou, e avisam o serviço em execução para reconciliar (sinal ao processo).
- RF-13: todo comando aceita `--config <caminho>` (padrão `/etc/cxnetvpn/config.toml`) e devolve código de saída diferente de zero em erro, com mensagem em português na saída de erro.
- RNF-01: nenhum comando aceita segredo por argumento (apareceria na lista de processos). Segredos são lidos de arquivo ou do terminal sem eco.
- RNF-02: a senha provisória é mostrada uma única vez no terminal e gravada só como resumo.

## Comportamento

### Primeira instalação

1. O provisionamento (spec 010) instala o binário, a unidade systemd e os diretórios.
2. O humano roda `cxnetvpn init` e responde: endereço público do hub (nome ou IP), primeiro IP autorizado, e-mail e nome do primeiro Admin.
3. O comando imprime a senha provisória e o endereço do painel.
4. O humano inicia o serviço e faz o primeiro login (spec 007).

### Recuperação

| Problema | Comando |
|---|---|
| Fiquei fora da lista de IPs | `cxnetvpn allowlist add <meu ip>` por SSH; se o SSH também está bloqueado, console serial da Oracle |
| Perdi o TOTP e os códigos de recuperação | `cxnetvpn admin reset --email` |
| Não há mais nenhum Admin | `cxnetvpn admin create` |
| Suspeita de regra errada no kernel | `cxnetvpn apply --dry-run`, depois `cxnetvpn apply` |

### Casos de erro

| Situação | Comportamento |
|---|---|
| Executado sem ser root | Recusa, com mensagem |
| Banco inexistente em comando que não seja `init` ou `backup restore` | Recusa, orientando a rodar `init` ou restaurar |
| `init` com banco já iniciado | Recusa, sem alterar nada |
| Serviço parado ao alterar estado | Altera o banco e avisa que a mudança valerá quando o serviço iniciar |

## Interfaces e contratos

- Comandos e opções acima são contrato: mudar nome ou significado exige atualizar esta spec e `docs/operacao/`.
- A CLI usa os mesmos pacotes do painel (`internal/store`, `internal/auth`, `internal/audit`); não duplica regra de negócio.

## Dados

- A CLI lê e grava o mesmo banco do serviço (SQLite em modo WAL permite o acesso concorrente).

## Critérios de aceite
- [ ] Teste: `init` em diretório vazio cria chaves, banco e Admin; segunda execução é recusada sem efeitos.
- [ ] Teste: `allowlist remove` do último IP é permitido pela CLI (com aviso) e recusado pelo painel.
- [ ] Teste: `admin reset` encerra as sessões e invalida o TOTP anterior.
- [ ] Teste: `apply --dry-run` não altera o kernel.
- [ ] Teste: comandos que alteram estado geram auditoria com autor `cli`.
- [ ] Teste: nenhum comando registra ou aceita segredo em argumento.

## Fora de escopo
- Cadastro de sites, pessoas e dispositivos pela CLI (é função do painel).
- CLI remota ou API de automação.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0006 — Painel HTTPS público com lista de IPs](decisions/0006-painel-https-publico-com-lista-de-ips.md)
