# 001 — Arquitetura

Status: aprovada
Depende de: 000

## Contexto

Define os componentes do CxNetVPN, quem é dono de cada dado, as integrações, a stack e as práticas de qualidade e operação. É o mapa que as specs 003 a 011 detalham.

## Visão dos componentes

```
        Pessoas (notebook, celular)                 Sites (Mikrotik RouterOS 7)
        cliente WireGuard                           cliente WireGuard, link independente
                 \                                         /
                  \  UDP (WireGuard)                      /  UDP (WireGuard)
                   v                                     v
        +------------------------------------------------------------+
        |  VPS Oracle — Ubuntu 24.04 — 1 OCPU, 1 GB                  |
        |                                                            |
        |   WireGuard do kernel (interface cxvpn0)                   |
        |   nftables (tabela inet cxnetvpn) — aplica as permissões   |
        |                                                            |
        |   cxnetvpn (binário Go único, serviço systemd)             |
        |     - painel web (HTTPS)        - reconciliador            |
        |     - monitor de túneis         - alertas (Telegram)       |
        |     - teste de alcance          - backup                   |
        |     - CLI de administração                                 |
        |   SQLite: /var/lib/cxnetvpn/cxnetvpn.db                    |
        +------------------------------------------------------------+
                 ^                       |                  ^
   HTTPS (lista de IPs)                  | HTTPS            | SSH (busca do backup)
   Admin e Operador                      v                  | servidor do provedor
   Monitoramento do NOC (/healthz)   API do Telegram
```

Tudo roda em uma única máquina. Não há mensageria, cache, API pública nem Docker (pulados por proporcionalidade; ver ADR 0001).

## Componentes e responsabilidades

| Componente | Responsabilidade | Spec |
|---|---|---|
| WireGuard do kernel | Túneis com sites e dispositivos; roteamento criptográfico por par | [003](003-hub-wireguard-e-enderecamento.md) |
| Endereçamento | Atribuir IPs de túnel e blocos de tradução; detectar conflitos | [003](003-hub-wireguard-e-enderecamento.md) |
| Firewall (nftables) | Negar por padrão; liberar dispositivo → redes dos sites permitidos; proteger o próprio hub | [004](004-firewall-e-permissoes.md) |
| Reconciliador | Levar WireGuard, rotas e firewall ao estado descrito no banco | [003](003-hub-wireguard-e-enderecamento.md), [004](004-firewall-e-permissoes.md) |
| Sites e script RouterOS | Cadastro de sites, redes, equipamentos, grupos; geração do script | [005](005-sites-e-script-routeros.md) |
| Pessoas e dispositivos | Cadastro de equipes, pessoas, dispositivos; configuração e QR | [006](006-pessoas-equipes-e-dispositivos.md) |
| Painel e autenticação | Telas, login com TOTP, papéis, lista de IPs, HTTPS | [007](007-painel-e-autenticacao.md) |
| Monitor, alertas, histórico | Estado dos túneis, alertas no Telegram, histórico, teste de alcance, auditoria | [008](008-monitoramento-alertas-e-historico.md) |
| CLI | Bootstrap do primeiro admin, recuperação, backup e restauração | [009](009-cli-e-bootstrap.md) |
| Operação | Provisionamento da VPS, deploy, backup, saúde | [010](010-operacao-vps-deploy-e-backup.md) |
| Verificação e CI | Dois níveis de verificação e GitHub Actions | [011](011-verificacao-e-ci.md) |

## Princípios de arquitetura

- **O banco é a fonte da verdade.** O estado do WireGuard, das rotas e do firewall é sempre derivado do banco por uma função pura (`estado desejado = f(banco, relógio)`). Nada é configurado à mão no hub.
- **Reconciliação idempotente.** Aplicar o estado desejado duas vezes dá o mesmo resultado. O reconciliador roda a cada mudança no banco e a cada 60 segundos (para validade vencida e autocorreção).
- **Negar por padrão.** Sem regra explícita, não passa: no firewall, nas rotas do painel e nas permissões.
- **Túneis sobrevivem ao processo.** A interface WireGuard vive no kernel. Parar, reiniciar ou atualizar o `cxnetvpn` não a remove nem altera pares inalterados.
- **Fronteira entre rede e painel.** Os pacotes de rede não conhecem HTTP nem SQL; os do painel não chamam o kernel. Ambos conversam pelos tipos e interfaces de `internal/core/`. A regra exata, que o teste de arquitetura confere, está em "Fronteira entre os lados".

## Estrutura de pacotes

```
cmd/cxnetvpn/         programa principal e CLI
internal/core/        tipos de domínio e interfaces compartilhadas (contrato entre rede e painel)
internal/ipam/        atribuição de endereços e detecção de conflito
internal/wg/          controle do WireGuard (interface, pares, leitura de estado)
internal/firewall/    geração e carga atômica do conjunto de regras nftables
internal/reconcile/   cálculo do estado desejado e aplicação
internal/routeros/    geração do script RouterOS
internal/clientconf/  geração da configuração e do QR de dispositivos
internal/monitor/     estado dos túneis e sessões de conexão
internal/netcheck/    teste de alcance (ICMP)
internal/config/      leitura e validação da configuração
internal/store/       acesso ao SQLite e execução das migrations
internal/auth/        senhas, TOTP, sessões, papéis, limite de tentativas
internal/web/         rotas, handlers, modelos de página, arquivos estáticos
internal/alert/       fila e envio de alertas (Telegram)
internal/audit/       registro de auditoria
internal/backup/      geração e restauração de backup
database/sqlite/      migrations SQL versionadas e descrição do esquema
test/netns/           testes de rede simulada em network namespaces
deploy/               unidade systemd, provisionamento, scripts remotos
scripts/              verify.sh, deploy.sh e utilitários
```

### Fronteira entre os lados

Cada pasta com código Go pertence a uma classe. A tabela diz o que cada classe não pode importar.

| Classe | Pastas | Não importa |
|---|---|---|
| Rede | `internal/ipam`, `internal/wg`, `internal/firewall`, `internal/reconcile`, `internal/routeros`, `internal/clientconf`, `internal/monitor`, `internal/netcheck` | nenhum pacote do painel; `net/http`; `database/sql`; `modernc.org/sqlite` |
| Painel | `internal/config`, `internal/store`, `internal/auth`, `internal/web`, `internal/alert`, `internal/audit`, `internal/backup`; `database/sqlite` (o código Go que houver ali) | nenhum pacote de rede; `github.com/vishvananda/netlink`; qualquer pacote sob `golang.zx2c4.com/wireguard` (o que inclui `wgctrl`) |
| Contrato | `internal/core` | nada de fora da biblioteca padrão; da biblioteca padrão, nem `net/http` nem `database/sql` |
| Composição | `cmd/cxnetvpn`, `test/netns` | sem restrição: é onde os dois lados são ligados e exercitados juntos |

- A proibição de um pacote vale também para os subpacotes dele (`net/http/httptest`, `database/sql/driver`, `internal/web/...`).
- Vale para todos os arquivos Go das pastas de cada lado, inclusive os de teste e os de subpastas.
- **Alcance indireto.** Um pacote de um lado também não pode importar um pacote do projeto que esteja fora dos dois lados (um utilitário em `test/`, por exemplo) se, por ele, chegar a um import proibido para o seu lado. Nos pacotes do caminho contam só os arquivos que não são de teste, porque são os que entram na compilação de quem importa. A conferência olha o código do projeto; não entra em bibliotecas externas.
- `internal/core` é conferido à parte, pela linha "Contrato": como os dois lados o importam, ele não pode trazer o que é proibido a um deles.
- Tudo o que existe em `internal/` é de rede, do painel ou é `core`. Pasta nova ou arquivo Go solto em `internal/` faz o teste falhar até ser classificado nesta tabela.
- Consequência prática: um lado só recebe do outro o que passa por `internal/core`. Quem liga cada implementação à sua interface é `cmd/cxnetvpn`. Um pacote de rede não lê `internal/config`: recebe os valores por parâmetro. Um pacote do painel não chama `internal/ipam` nem `internal/routeros`: usa `core.Allocator` e `core.ScriptGenerator`.
- O teste confere imports. "Chamar o kernel" por outro caminho (executar um comando, chamada de sistema direta) em pacote do painel não é pego por ele: é conferência do revisor.

## Dados

Todas as entidades pertencem ao monólito e ficam no SQLite. Esquema e migrations em [database/sqlite/](../database/sqlite/README.md).

| Entidade | Descrição | Retenção |
|---|---|---|
| Site | PoP ou cidade com um Mikrotik de gerência | enquanto existir |
| Rede de gerência | Bloco de IP atrás do Mikrotik de um site (real e, se traduzido, o bloco único da VPN) | enquanto o site existir |
| Equipamento | Dispositivo de gerência cadastrado para teste de alcance | enquanto o site existir |
| Grupo de sites | Agrupamento para permissão (ex.: região, DWDM) | enquanto existir |
| Equipe | Agrupamento de pessoas (ex.: Interna, Consultoria NOC) | enquanto existir |
| Pessoa | Quem usa a VPN; pode ter papel no painel e validade | enquanto existir; dados removidos a pedido |
| Dispositivo | Aparelho de uma pessoa, com chave pública e IP próprios | enquanto existir; revogado fica 12 meses para o histórico |
| Sessão do painel | Login ativo | até expirar (12 h de inatividade, 7 dias no máximo) |
| IP autorizado | Origem permitida para painel e SSH | enquanto existir |
| Conexão | Período em que um site ou dispositivo esteve conectado | 12 meses |
| Alerta | Alerta gerado e seu estado de envio | 12 meses |
| Registro de auditoria | Ação administrativa | 12 meses |

Chaves privadas WireGuard de sites e dispositivos **não são dados do sistema**: nunca são gravadas (ADR 0005). A chave privada do hub fica em arquivo fora do banco.

## Integrações externas

| Integração | Uso | Se falhar |
|---|---|---|
| API do Telegram | Envio de alertas | Alerta fica na fila; novas tentativas com espera crescente (1 min, 2, 4… até 30 min); pendência visível no painel; nada trava |
| Let's Encrypt (só com domínio) | Certificado HTTPS | Mantém o certificado atual até vencer; avisa no painel e no `/healthz` com 14 dias de antecedência; modo de certificado próprio segue disponível |
| Monitoramento do NOC | Consulta `/healthz` | Sem efeito no hub; o NOC perde o vigia |
| Servidor de backup do provedor | Busca o backup por SSH | Backups locais continuam sendo gerados (7 dias); alerta no Telegram se ninguém buscar por 48 h |
| GitHub | Código, CI e binários de versão, em repositório público (ADR 0011) | Hub em produção não depende do GitHub para funcionar |

## Interfaces

- **Painel web** (HTTPS): Admin e Operador. Sem API JSON pública; os trechos atualizados por HTMX são fragmentos HTML do próprio painel.
- **CLI** (`cxnetvpn`, na VPS, como root): bootstrap, recuperação, backup e restauração.
- **`/healthz`**: verificação de saúde para o monitoramento do NOC.
- **WireGuard** (UDP): sites e dispositivos.

## Contratos

- Não há API HTTP pública nem sistema de eventos; por isso **não há `openapi.yaml` nem `asyncapi.yaml`** (ADR 0001). Se uma API JSON for criada no futuro, ela nasce com `openapi.yaml` na raiz.
- O contrato interno entre rede e painel são as interfaces de `internal/core/`, mantidas pelo Arquiteto.
- O esquema do banco é contrato: [database/sqlite/](../database/sqlite/README.md).
- O formato do script RouterOS e da configuração de dispositivo é fixado por arquivos de referência nos testes (specs 005 e 006).

## Autenticação e autorização

- Painel: contas locais, senha (Argon2id) + TOTP obrigatório; papéis Admin e Operador; detalhes na [spec 007](007-painel-e-autenticacao.md).
- VPN: a chave WireGuard do dispositivo identifica a pessoa; a permissão é aplicada no firewall do hub ([spec 004](004-firewall-e-permissoes.md)).
- Primeiro Admin: criado por CLI na VPS ([spec 009](009-cli-e-bootstrap.md)).

## Stack

| Item | Escolha |
|---|---|
| Linguagem | Go, versão estável mais recente no início da Fase 0, fixada em `go.mod` |
| Alvo de build | `linux/amd64`, `CGO_ENABLED=0`, binário estático único |
| Web | `net/http` e `html/template` da biblioteca padrão; HTMX embutido no binário (sem CDN) |
| WireGuard | `golang.zx2c4.com/wireguard/wgctrl` + `github.com/vishvananda/netlink` (interface, endereços, rotas) |
| Firewall | nftables, carga atômica via `nft -f -` com o conjunto de regras completo |
| Banco | SQLite com `modernc.org/sqlite` (Go puro), modo WAL |
| Migrations | Arquivos SQL embutidos, executor próprio mínimo |
| Senhas e criptografia | `golang.org/x/crypto` (Argon2id, Curve25519), AES-256-GCM da biblioteca padrão |
| TOTP | `github.com/pquerna/otp` (RFC 6238) |
| QR | `github.com/skip2/go-qrcode` |
| ICMP | `github.com/prometheus-community/pro-bing` |
| Configuração | TOML com `github.com/BurntSushi/toml` |
| Identificadores públicos | ULID com `github.com/oklog/ulid/v2` |
| Backup cifrado | `filippo.io/age` como biblioteca |
| HTTPS | Próprio binário; `golang.org/x/crypto/acme/autocert` quando houver domínio |
| Logs | `log/slog` em JSON para o journald |
| Telegram | Chamadas HTTP diretas à Bot API, sem biblioteca |

Incluir uma dependência fora desta tabela exige aprovação do Arquiteto e atualização desta spec.

| Infraestrutura | Escolha |
|---|---|
| Produção | VPS Oracle VM.Standard.E2.1.Micro, Ubuntu 24.04 LTS, serviço systemd nativo |
| Desenvolvimento | Máquina local Debian 13; rede simulada com network namespaces |
| Git | Repositório público no GitHub, com o `main` protegido (ADR 0011); GitHub Actions |
| Licença | Sem licença: nenhuma licença concedida; software de uso interno (ADR 0011) |
| Documentação | Markdown em `./docs/` |

## Qualidade e operação (resumo)

| Tema | Regra | Detalhe |
|---|---|---|
| Testes | Dois níveis: `make verify-quick` e `make verify-full`; cobertura mínima de 80% nos pacotes `ipam`, `firewall`, `reconcile`, `routeros`, `clientconf`, `auth` | [011](011-verificacao-e-ci.md) |
| Qualidade de código | `gofmt`, `go vet`, `golangci-lint` (staticcheck, gosec); hook de pre-commit com `gitleaks` e o nível rápido | [011](011-verificacao-e-ci.md) |
| CI | GitHub Actions roda o nível completo em todo PR e no `main`; tag gera binário + SHA-256 | [011](011-verificacao-e-ci.md) |
| Ambientes | Desenvolvimento e produção; sem homologação; piloto de 2 a 3 sites | [010](010-operacao-vps-deploy-e-backup.md) |
| Configuração e segredos | `/etc/cxnetvpn/config.toml`; segredos em arquivos separados `0600`; nada secreto nem dado real da rede no Git, que é público | [010](010-operacao-vps-deploy-e-backup.md) |
| Observabilidade | Logs JSON no journald (30 dias); `/healthz`; sem Prometheus nem tracing | [008](008-monitoramento-alertas-e-historico.md), [010](010-operacao-vps-deploy-e-backup.md) |
| Segurança | Ver "Ameaças principais" abaixo; `govulncheck`, `gitleaks` e Dependabot no CI | [004](004-firewall-e-permissoes.md), [007](007-painel-e-autenticacao.md) |
| Versões | SemVer, tags `vX.Y.Z`, `CHANGELOG.md` | [010](010-operacao-vps-deploy-e-backup.md) |
| Migrations | Versionadas, só para frente; cópia do banco antes de migrar | [database/sqlite/](../database/sqlite/README.md) |
| Backup | Diário, cifrado, buscado por servidor do provedor; 30 dias; restauração testada | [010](010-operacao-vps-deploy-e-backup.md) |

## Ameaças principais

| # | Ameaça | Defesa principal |
|---|---|---|
| A1 | Credencial do painel roubada | TOTP obrigatório; lista de IPs; bloqueio por tentativas; alerta de bloqueio |
| A2 | Configuração de dispositivo vazada (chave privada) | Revogação por dispositivo em 1 minuto; histórico mostra IP de origem; validade opcional |
| A3 | Mikrotik de site comprometido | O site não inicia conexão para pessoas nem para outros sites; só responde |
| A4 | Usuário legítimo tentando alcançar site sem permissão | Firewall do hub nega por padrão; a configuração do cliente não é o controle |
| A5 | Backup vazado | Backup cifrado com chave pública; a chave de leitura não fica na VPS nem no servidor de backup |
| A6 | Ataque à superfície pública (HTTPS, SSH) | Lista de IPs no firewall e na aplicação; SSH só com chave; atualizações automáticas |
| A7 | Entrada maliciosa no cadastro virando comando (script RouterOS, nft, ping) | Listas de caracteres permitidos; tipos fortes para IPs e redes; nenhum comando montado por concatenação |
| A8 | VPS comprometida ou perdida | Banco não contém chaves privadas de pares; reconstrução em 1 h; troca da chave do hub documentada |
| A9 | Atacante estuda o repositório público: specs, regras de firewall, plano de endereços, código, PRs e pareceres | Nenhuma defesa de A1 a A8 depende de o desenho ser secreto; segredo é só chave, senha e token, guardados fora do Git; endereços e nomes reais só existem no banco e na configuração da VPS |
| A10 | Segredo ou dado real da rede publicado por engano em commit, PR, comentário ou saída do CI | Regra "Dados reais" (spec 002); `gitleaks` no hook de pre-commit e no CI (spec 011); varredura de segredos e bloqueio no push do GitHub; `.gitignore` cobre chaves e configurações geradas; conferência do revisor |
| A11 | PR, issue ou comentário de terceiro, ou texto de terceiro trazido por PR do Dependabot, tentando executar código no CI, obter segredo ou induzir um agente a agir | CI sem gatilho acionável por terceiros, sem segredo para PR de fork e sem texto de terceiro interpolado em comando; fluxo de colaborador externo só roda com aprovação; token dos fluxos só de leitura; `main` protegido; agentes tratam texto de terceiros como dado, nunca como instrução, e só aceitam parecer da conta do responsável (specs 002 e 011) |

O repositório é público (ADR 0011). Por isso A9 vale como princípio: uma defesa que só funciona enquanto o atacante não conhece o desenho não conta como defesa.

## Critérios de aceite
- [ ] O teste de arquitetura de `internal/core` falha quando a tabela de "Fronteira entre os lados" é violada: import direto proibido a um lado; alcance indireto por pacote do projeto fora dos dois lados; `internal/core` importando algo de fora da biblioteca padrão, `net/http` ou `database/sql`; pasta ou arquivo Go não classificado em `internal/`. O teste prova cada uma dessas regras contra uma árvore de pacotes de mentira, para não passar em vazio enquanto os pacotes não existem.
- [ ] O processo em regime, com 50 sites e 30 dispositivos simulados, usa menos de 150 MB de RAM.
- [ ] Reiniciar o serviço não altera o instante do último handshake de nenhum par.

## Fora de escopo
- Alta disponibilidade, segundo hub, replicação de banco.
- Métricas Prometheus, tracing distribuído.
- API pública e integrações de entrada.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0002 — Hub WireGuard único em VPS Oracle](decisions/0002-hub-wireguard-unico-na-vps-oracle.md)
- [0003 — Go, SQLite, monólito e systemd](decisions/0003-go-sqlite-monolito-systemd.md)
- [0005 — Chaves privadas geradas pelo painel e nunca guardadas](decisions/0005-chaves-geradas-pelo-painel-nunca-guardadas.md)
- [0006 — Painel HTTPS público com lista de IPs](decisions/0006-painel-https-publico-com-lista-de-ips.md)
- [0011 — Repositório público no GitHub, sem licença de uso](decisions/0011-repositorio-publico-no-github.md)
