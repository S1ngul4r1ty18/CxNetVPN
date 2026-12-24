# 004 — Firewall e permissões

Status: rascunho
Depende de: 001, 003

## Contexto

A permissão de acesso da VPN é aplicada no hub, pelo nftables. A configuração do cliente WireGuard apenas decide o que o aparelho envia pelo túnel; quem decide o que passa é o hub. Esta spec define o modelo de permissão, as regras geradas e a proteção do próprio hub.

## Requisitos

- RF-01: uma **equipe** recebe acesso a zero ou mais **grupos de sites**. Uma pessoa pertence a exatamente uma equipe. Um site pode pertencer a vários grupos.
- RF-02: um dispositivo alcança um site se, e somente se: o dispositivo está `ativo`; a pessoa está `ativa` e dentro da validade; a equipe da pessoa tem acesso a algum grupo que contém o site; o site não está `desativado` (está `pendente` ou `ativo`). O site `pendente` conta porque já entra no estado desejado (spec 003); enquanto ele não faz o primeiro handshake, a permissão existe mas não há túnel por onde o tráfego passe.
- RF-03: a permissão vale para todos os blocos efetivos das redes de gerência do site e para o IP de túnel do Mikrotik, em qualquer protocolo e porta.
- RF-04: tudo o que não é permitido por RF-02 é descartado. Em particular: site → dispositivo (exceto resposta), site → site, dispositivo → dispositivo, qualquer coisa → internet pelo hub.
- RF-05: o conjunto de regras é gerado por inteiro a partir do banco e carregado de forma atômica (uma única transação do nftables). Nunca se edita regra por regra.
- RF-06: o firewall também protege o próprio hub (cadeia de entrada), conforme a tabela "Entrada no hub".
- RF-07: validade vencida de uma pessoa tira o acesso no ciclo seguinte do reconciliador (até 60 segundos) e gera um registro de auditoria `acesso expirado` (ação gravada como `access_expired`; autor: o sistema; spec 008, RF-23).
- RF-08: o painel mostra, para qualquer pessoa, a lista efetiva de sites que ela alcança e por qual equipe e grupo (explicação da permissão).
- RNF-01: revogar um dispositivo ou uma pessoa tira o acesso em até 5 segundos, incluindo conexões já estabelecidas.
- RNF-02: carregar o conjunto de regras para 50 sites e 30 dispositivos leva menos de 500 ms.

## Comportamento

### Tabela e cadeias

Tudo fica na tabela `inet cxnetvpn`, de propriedade exclusiva do CxNetVPN. O provisionamento remove as regras de firewall que vêm na imagem da Oracle (spec 010), para não haver duas fontes de regras.

**Encaminhamento** (política: descartar)

1. Conexão estabelecida ou relacionada → aceita.
2. Entrada por `cxvpn0`, saída por `cxvpn0`, par (origem, destino) presente no conjunto `perm` → aceita.
3. Resto → descarta e conta.

O conjunto `perm` é um conjunto de pares concatenados `endereço de origem . rede de destino`, com um elemento para cada combinação (IP de túnel do dispositivo, destino permitido). Os destinos permitidos de um site são os blocos efetivos de suas redes de gerência e o IP de túnel do seu Mikrotik (RF-03). Exemplos: `10.255.10.5 . 10.254.7.0/24` e `10.255.10.5 . 10.255.1.7`.

**Entrada no hub** (política: descartar)

| Origem | Destino | Regra |
|---|---|---|
| Qualquer | UDP porta do WireGuard | Aceita |
| Lista de IPs autorizados | TCP 443 (painel, `/healthz`) | Aceita |
| Dispositivos da VPN | TCP 443 no IP do hub na VPN | Aceita |
| Lista de IPs autorizados | TCP 22 (SSH) | Aceita |
| Dispositivos de pessoas com papel Admin | TCP 22 no IP do hub na VPN | Aceita |
| Qualquer | TCP 80 | Aceita **somente** no modo de certificado com domínio (desafio do Let's Encrypt); fechada caso contrário |
| Qualquer | ICMP eco | Aceita com limite de 5 por segundo |
| Interface local | Qualquer | Aceita |
| Estabelecida ou relacionada | — | Aceita |
| Resto | — | Descarta e conta |

**Saída do hub:** liberada (teste de alcance, Telegram, Let's Encrypt, atualizações do sistema).

Não há NAT no hub.

### Revogação com conexão em andamento

Ao remover um elemento de `perm`, as conexões já rastreadas continuariam passando pela regra de "estabelecida". Por isso, ao revogar, o CxNetVPN também remove do rastreamento de conexões as entradas cuja origem é o IP de túnel revogado. Para dispositivo revogado, a remoção do par WireGuard (spec 003) já interrompe todo o tráfego.

### Proteção contra trancar a si mesmo

- A lista de IPs autorizados nunca pode ficar vazia pelo painel: remover o último IP é recusado.
- O painel recusa remover o IP de origem da própria sessão sem uma confirmação explícita.
- A CLI na VPS pode sempre editar a lista (spec 009). Último recurso: console serial da Oracle.

### Geração das regras

- A geração é uma função pura (`banco → texto do conjunto de regras`), coberta por testes com arquivos de referência.
- Endereços e redes são tipos fortes (`netip.Addr`, `netip.Prefix`) do início ao fim; nenhum texto vindo de usuário é interpolado no conjunto de regras (ameaça A7).
- A carga usa `nft -f -` com o conteúdo pela entrada padrão, argumentos fixos, sem shell.
- Antes de carregar, valida com `nft -c -f -`. Se a validação falhar, mantém as regras atuais, registra erro e marca o `/healthz` como degradado.

### Casos de erro

| Situação | Comportamento |
|---|---|
| Tabela `inet cxnetvpn` ausente (primeira execução, reinício da máquina) | Cria na inicialização, antes de aceitar tráfego |
| Outra tabela de firewall presente no sistema | Aviso no log e no `/healthz` (pode haver regra conflitante) |
| Falha ao carregar | Mantém as regras anteriores; nova tentativa no ciclo seguinte |
| Serviço parado | As regras permanecem como estavam (negar por padrão continua valendo) |
| Reinício da máquina | A unidade systemd carrega um conjunto mínimo (negar tudo, liberar WireGuard, SSH e 443 da última lista de IPs salva em arquivo) antes de o serviço subir |

## Interfaces e contratos

- Interfaces em `internal/core/`: `FirewallController` (`Apply(ruleset)`, `Validate(ruleset)`), `PermissionResolver` (resolve dispositivo → blocos permitidos, e explica o caminho).
- Banco: `teams`, `team_site_groups`, `site_groups`, `site_group_members`, `allowed_ips` em [database/sqlite/](../database/sqlite/README.md).
- Os estados entre crases (`ativo`, `ativa`, `pendente`, `desativado`) são rótulos de tela; os valores gravados, em inglês, estão na spec 003 ("Valores gravados"). Os nomes de ação da auditoria seguem a spec 008 (RF-23).
- Arquivos de referência: `internal/firewall/testdata/*.nft`.

## Dados

- Permissões e lista de IPs autorizados: banco.
- Cópia da lista de IPs para o reinício da máquina: `/var/lib/cxnetvpn/boot.nft`, regravada a cada mudança.

## Critérios de aceite
- [ ] Teste de unidade: `PermissionResolver` cobre os casos — pessoa em equipe sem grupos; site em dois grupos; pessoa suspensa; validade vencida; site desativado (não alcança); site pendente (alcança).
- [ ] Teste com arquivo de referência: o conjunto de regras gerado para um cenário fixo é idêntico ao esperado.
- [ ] Teste de rede simulada: dispositivo com permissão alcança o equipamento do site A e não alcança o do site B.
- [ ] Teste de rede simulada: equipamento atrás do site A não consegue iniciar conexão para o dispositivo nem para o site B.
- [ ] Teste de rede simulada: dispositivo não alcança outro dispositivo nem a internet pelo hub.
- [ ] Teste de rede simulada: uma conexão TCP aberta cai em até 5 segundos após a revogação.
- [ ] Teste de unidade: nome de site ou de grupo com caracteres especiais não altera o conjunto de regras gerado (não há interpolação de texto).
- [ ] Teste: remover o último IP autorizado pelo painel é recusado.

## Fora de escopo
- Permissão por rede dentro do site, por porta ou por protocolo.
- Permissão direta por pessoa ou por site individual (usa-se equipe e grupo, que podem ter um único membro).
- Firewall IPv6 além de descartar tudo que não seja o próprio WireGuard e o painel.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0006 — Painel HTTPS público com lista de IPs](decisions/0006-painel-https-publico-com-lista-de-ips.md)
