# 010 — Operação: VPS, deploy e backup

Status: rascunho
Depende de: 001, 003, 004, 009

## Contexto

O hub roda em uma única VPS gratuita. A operação precisa ser simples o bastante para uma pessoa manter e segura o bastante para um sistema que dá acesso à rede de gerência. Esta spec define como a VPS é criada e preparada, como uma versão nova chega até ela, como o backup funciona e como o hub é reconstruído em até 1 hora.

Agentes só executam comandos na VPS com confirmação do humano a cada execução (ADR 0010).

## Requisitos

### Criação e provisionamento
- RF-01: `docs/operacao/criar-vps.md` descreve, passo a passo, o que o humano faz no console da Oracle: criar a instância VM.Standard.E2.1.Micro com Ubuntu 24.04 LTS, reservar um IP público, cadastrar a chave SSH e abrir na lista de segurança da rede: UDP na porta do WireGuard (de qualquer origem), TCP 443 e TCP 22 (dos IPs autorizados) e TCP 80 (só no modo com domínio).
- RF-02: `deploy/provision.sh` prepara a VPS e é **idempotente**. Ele:
  - instala `wireguard-tools`, `nftables` e atualizações de segurança automáticas;
  - remove as regras de firewall que vêm na imagem da Oracle e o serviço que as recarrega, deixando o nftables do CxNetVPN como única fonte;
  - liga o encaminhamento IPv4 de forma persistente;
  - cria o usuário de sistema `cxnetvpn` e os diretórios `/etc/cxnetvpn` (`0750`), `/var/lib/cxnetvpn` (`0750`), `/var/backups/cxnetvpn` (`0750`), `/opt/cxnetvpn/releases`;
  - endurece o SSH: só chave, sem login de root por senha, sem encaminhamento desnecessário;
  - cria 1 GB de área de troca;
  - limita o journald a 30 dias e 200 MB;
  - instala a unidade systemd e a unidade de regras mínimas de inicialização (spec 004);
  - cria o usuário restrito de backup (RF-12).
- RF-03: o serviço roda como o usuário `cxnetvpn`, sem root, com as capacidades `CAP_NET_ADMIN`, `CAP_NET_RAW` e `CAP_NET_BIND_SERVICE`, e com as restrições do systemd: `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `ReadWritePaths` limitado a `/var/lib/cxnetvpn` e `/var/backups/cxnetvpn`, `RestrictAddressFamilies` ao necessário, `SystemCallFilter` do perfil de serviço, `MemoryMax=300M`, reinício automático em falha.

### Configuração e segredos
- RF-04: configuração em `/etc/cxnetvpn/config.toml` (sem segredos). O repositório traz `config.example.toml` com todos os campos comentados e valores fictícios.
- RF-05: segredos em arquivos separados, `0600`, dono `cxnetvpn`: `hub.key` (chave privada do hub), `app.key` (cifra o TOTP), `ca.key` (autoridade interna), `secrets.toml` (token do Telegram).
- RF-06: o serviço recusa iniciar se algum arquivo de segredo tiver permissão mais aberta que `0600`.
- RF-07: nenhum segredo vai para o Git, para log ou para variável de ambiente visível a outros processos.
- RF-25: o `config.example.toml` traz o campo `display_name` da seção `[web]` (spec 007, RF-33) com o valor fictício `Provedor Exemplo - VPN de Gerência`. O nome real do provedor nunca entra no repositório, em teste, exemplo, commit ou PR (spec 002, "Dados reais"): é preenchido pelo humano diretamente no `/etc/cxnetvpn/config.toml` da VPS, e agentes não o escrevem.

### Deploy
- RF-08: o GitHub Actions publica, para cada tag `vX.Y.Z`, o binário `linux/amd64` e o arquivo de somas SHA-256 (spec 011).
- RF-09: `make deploy VERSION=vX.Y.Z` (executa `scripts/deploy.sh`), disparado da máquina de desenvolvimento:
  1. baixa o binário da versão e confere o SHA-256;
  2. mostra o que será feito e **pede confirmação**;
  3. envia o binário por SSH para `/opt/cxnetvpn/releases/vX.Y.Z/`;
  4. na VPS: copia o banco para `/var/lib/cxnetvpn/pre-vX.Y.Z.db`, aponta o link `/opt/cxnetvpn/current` para a nova versão e reinicia o serviço;
  5. consulta `/healthz` por até 60 segundos;
  6. se não ficar saudável: volta o link para a versão anterior, restaura a cópia do banco, reinicia e informa a falha com as últimas linhas do log.
- RF-10: o deploy não derruba túneis (spec 001). O painel fica indisponível por no máximo 10 segundos.
- RF-11: ficam guardadas as 3 últimas versões em `/opt/cxnetvpn/releases` e as 3 últimas cópias de banco de antes de deploy.

### Backup
- RF-12: todo dia às 03:00 (horário de Brasília) o serviço gera `/var/backups/cxnetvpn/cxnetvpn-AAAAMMDD-HHMM.tar.age`, contendo: cópia consistente do banco (`VACUUM INTO`), `config.toml`, `hub.key`, `app.key`, `ca.key`, `secrets.toml` e um manifesto com versão e somas.
- RF-13: o arquivo é cifrado com `age` para uma **chave pública** configurada. A chave de leitura correspondente não fica na VPS nem no servidor de backup: o humano a guarda fora (gerenciador de senhas e cópia impressa).
- RF-14: a VPS mantém os 7 backups mais recentes. O servidor do provedor busca por SSH, com o usuário `cxbackup`, que só consegue ler o diretório de backups (comando forçado de leitura, sem terminal, sem encaminhamento, origem restrita à lista de IPs).
- RF-15: `docs/operacao/backup.md` traz a tarefa agendada para o servidor do provedor: busca diária e retenção de 30 dias no destino.
- RF-16: cada busca fica registrada na VPS. Se nenhuma busca ocorrer em 48 horas, sai alerta no Telegram (spec 008) e o `/healthz` passa a degradado.
- RF-17: `cxnetvpn backup restore <arquivo> --identity <chave>` restaura banco, configuração e segredos em uma VPS provisionada, recusando sobrescrever um banco existente sem `--force`.

### Reconstrução do hub
- RF-18: `docs/operacao/reconstruir-hub.md` é o roteiro completo: criar VPS, provisionar, enviar o binário, restaurar o backup, religar o IP reservado (ou trocar o DNS, ou reconfigurar os sites; ADR 0007), iniciar e conferir.
- RF-19: restaurada a `hub.key`, os sites e dispositivos reconectam sozinhos, sem nenhuma mudança neles, desde que o endereço público do hub seja o mesmo.
- RF-20: ensaio de reconstrução a cada 3 meses, em uma VPS temporária ou em rede simulada, com o tempo medido e anotado em `docs/operacao/ensaios.md`.

### Saúde
- RF-21: `GET /healthz` responde sem login, só para a lista de IPs. Corpo JSON com `status` (`ok`, `degradado`, `falha`) e as verificações: banco, interface WireGuard, última reconciliação (menos de 3 minutos), firewall carregado, último backup gerado (menos de 26 horas), última busca de backup (menos de 48 horas), certificado (mais de 14 dias), fila de alertas, disco. Código 200 para `ok` e `degradado`, 503 para `falha`.
- RF-22: `docs/operacao/monitoramento.md` explica como cadastrar o `/healthz` e a porta do WireGuard no monitoramento do NOC.
- RF-23: o `/healthz` não revela versões de componentes, endereços nem nomes de sites.

### Versões
- RF-24: SemVer. Tag `vX.Y.Z` no `main`. O `CHANGELOG.md` recebe a seção da versão no commit da tag. Mudança incompatível de banco ou de configuração só em versão maior, com nota de migração.

### Não funcionais
- RNF-01: RTO de 1 hora e RPO de 24 horas (spec 000).
- RNF-02: `provision.sh` termina em menos de 10 minutos em uma VPS nova.
- RNF-03: o backup diário leva menos de 1 minuto e tem menos de 50 MB com 12 meses de histórico.
- RNF-04: `deploy.sh` e `provision.sh` passam no `shellcheck` sem avisos.

## Comportamento

### Ambientes

| Ambiente | Onde | Rede |
|---|---|---|
| Desenvolvimento | Máquina local Debian 13 | Namespaces simulando hub, sites e dispositivos |
| Produção | VPS Oracle | Real |

Não há homologação. O risco é coberto pelos testes de rede simulada, pela volta automática do deploy e pelo piloto de 2 a 3 sites antes dos demais.

### Risco da VPS gratuita

A Oracle pode recuperar instâncias gratuitas ociosas ou encerrar contas gratuitas. Mitigações: o roteiro de reconstrução; o backup fora da VPS; o endereço público do hub como configuração; a verificação, no roteiro de criação, da política vigente de recuperação de instâncias ociosas. Ver ADR 0002.

### Casos de erro

| Situação | Comportamento |
|---|---|
| Deploy sem confirmação | Não executa |
| SHA-256 não confere | Aborta antes de enviar |
| Migration falha ao iniciar a nova versão | Serviço não fica saudável; o deploy volta versão e banco |
| Disco cheio ao gerar backup | Backup falha; alerta; mantém os anteriores |
| Chave pública do `age` não configurada | Serviço inicia, `/healthz` degradado, alerta diário; backup não é gerado sem cifra |
| Restauração com chave errada | Falha sem alterar nada |

## Interfaces e contratos

- Arquivos: `deploy/provision.sh`, `deploy/cxnetvpn.service`, `deploy/cxnetvpn-boot-firewall.service`, `scripts/deploy.sh`, `config.example.toml`.
- Documentação: `docs/operacao/criar-vps.md`, `backup.md`, `reconstruir-hub.md`, `monitoramento.md`, `ensaios.md`, `atualizar.md`.
- `/healthz`: formato acima é contrato com o monitoramento do NOC.

## Dados

- Backups: 7 dias na VPS, 30 dias no servidor do provedor.
- Cópias de banco de antes de deploy: as 3 últimas.
- Logs: 30 dias no journald.

## Critérios de aceite
- [ ] Teste: `provision.sh` rodado duas vezes em um container Ubuntu 24.04 termina sem erro e sem diferença na segunda execução.
- [ ] Teste: o serviço recusa iniciar com `hub.key` em `0644`.
- [ ] Teste: o `config.example.toml` passa na validação da configuração e o seu `display_name` é exatamente `Provedor Exemplo - VPN de Gerência`.
- [ ] Teste automatizado no nível completo: gerar backup, restaurar em diretório limpo com a chave de teste, comparar banco e segredos.
- [ ] Teste: restaurar com chave errada falha sem efeitos.
- [ ] Teste: `deploy.sh` contra um alvo simulado com binário que não fica saudável volta para a versão anterior e restaura o banco.
- [ ] Teste: o `/healthz` passa a `degradado` quando a última busca de backup tem mais de 48 horas.
- [ ] `shellcheck` limpo nos scripts.
- [ ] Ensaio: reconstrução completa cronometrada em até 1 hora.

## Fora de escopo
- Infraestrutura como código para a Oracle (Terraform).
- Deploy automático a partir do GitHub.
- Segundo destino de backup.
- Homologação.

## Decisões relacionadas
- [0002 — Hub WireGuard único em VPS Oracle](decisions/0002-hub-wireguard-unico-na-vps-oracle.md)
- [0003 — Go, SQLite, monólito e systemd](decisions/0003-go-sqlite-monolito-systemd.md)
- [0007 — Endereço público do hub sem domínio definido](decisions/0007-endereco-publico-do-hub.md)
- [0008 — Backup buscado por servidor do provedor](decisions/0008-backup-buscado-por-servidor-do-provedor.md)
- [0010 — Agentes na VPS só com confirmação](decisions/0010-agentes-na-vps-com-confirmacao.md)
