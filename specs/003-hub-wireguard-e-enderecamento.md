# 003 — Hub WireGuard e endereçamento

Status: rascunho
Depende de: 000, 001

## Contexto

O hub é o ponto único por onde passam todos os túneis. Esta spec define a interface WireGuard do hub, o plano de endereços, a forma de lidar com redes de gerência repetidas entre sites e o reconciliador que mantém o kernel igual ao banco.

Não se sabe ainda se as redes de gerência dos sites se repetem (ADR 0004, provisória). Por isso cada site escolhe entre dois modos: rota direta ou tradução 1:1.

## Requisitos

- RF-01: o hub mantém uma interface WireGuard `cxvpn0`, criada pelo próprio `cxnetvpn`, com porta UDP configurável (padrão 51820) e MTU configurável (padrão 1420).
- RF-02: a chave privada do hub é gerada na primeira execução e gravada em `/etc/cxnetvpn/hub.key` (`0600`). Nunca vai para o banco nem para os logs. Entra no backup cifrado.
- RF-03: cada site e cada dispositivo recebe um IP de túnel único e estável, atribuído automaticamente do bloco correspondente.
- RF-04: cada rede de gerência de um site tem um **modo**: `direto` (o hub roteia para o bloco real) ou `traduzido` (o hub roteia para um bloco único atribuído pelo CxNetVPN, e o Mikrotik faz a tradução 1:1 para o bloco real).
- RF-05: o cadastro recusa uma rede de gerência cujo **bloco efetivo** (o real, se `direto`; o atribuído, se `traduzido`) se sobreponha a outro bloco efetivo de qualquer site ou a qualquer bloco reservado da VPN. A mensagem de erro indica o conflito e oferece o modo `traduzido`.
- RF-06: no modo `traduzido`, o bloco atribuído tem o mesmo tamanho de prefixo do bloco real (necessário para a tradução 1:1). Prefixos aceitos: de /16 a /30.
- RF-07: o reconciliador calcula o estado desejado (pares, IPs permitidos por par, rotas) a partir do banco e aplica somente a diferença. Pares inalterados não são tocados.
- RF-08: o reconciliador roda a cada mudança relevante no banco e a cada 60 segundos.
- RF-09: pares e rotas presentes no kernel e ausentes do estado desejado são removidos (autocorreção de mudança manual).
- RF-10: `public_endpoint` é validado na carga da configuração como endereço IP ou nome de host, pela regra de "Endereço público do hub". O valor vai para o script RouterOS e para a configuração de dispositivo fora de comentário (ameaça A7).
- RNF-01: uma mudança no banco está aplicada no kernel em até 5 segundos.
- RNF-02: parar ou reiniciar o `cxnetvpn` não remove a interface nem os pares (spec 001).
- RNF-03: reconciliar 50 sites e 30 dispositivos leva menos de 1 segundo.

## Comportamento

### Plano de endereços (padrões, todos configuráveis antes do primeiro site)

| Bloco | Padrão | Uso |
|---|---|---|
| Super-rede da VPN | `10.255.0.0/16` | Tudo que é endereço de túnel |
| Hub | `10.255.0.1` | Endereço do hub na VPN (painel por dentro da VPN, origem do teste de alcance) |
| Reservado ao segundo hub | `10.255.0.2` | Não usado no MVP |
| Sites | `10.255.1.0/24` a `10.255.3.0/24` | IP de túnel dos Mikrotiks (até 762) |
| Dispositivos | `10.255.10.0/24` | IP de túnel dos aparelhos das pessoas (até 254) |
| Tradução 1:1 | `10.254.0.0/16` | Blocos únicos atribuídos às redes de gerência no modo `traduzido` |

- A faixa `100.64.0.0/10` (CGNAT) é evitada de propósito, por ser comum na rede de um provedor.
- Os blocos são validados na inicialização: não podem se sobrepor entre si. Depois que existe o primeiro site, mudar um bloco exige migração manual documentada (fora do MVP).
- Um IP liberado só é reutilizado após 12 meses, para o histórico não se confundir (quarentena).
  - A contagem começa no instante em que o IP deixa de ser usado: a remoção do site ou a revogação do dispositivo (remover uma pessoa revoga os dispositivos dela; spec 006).
  - O IP volta a poder ser atribuído 12 meses depois desse instante; no instante exato do fim da quarentena já pode.
  - O expurgo do dispositivo revogado, que também acontece 12 meses depois da revogação (spec 006), não reinicia a contagem: o IP fica 12 meses fora de uso, não 24.
  - Para o alocador, um IP está indisponível enquanto pertence a um site ou dispositivo que consta do cadastro, em qualquer estado (um site `desativado` mantém o seu IP; um dispositivo `revogado` ainda não expurgado também), ou enquanto está na quarentena, gravada no momento da remoção ou da revogação com o instante do fim.

### Pares no hub

| Par | IPs permitidos no hub (`AllowedIPs`) |
|---|---|
| Site | IP de túnel do site `/32` + blocos efetivos de suas redes de gerência |
| Dispositivo | IP de túnel do dispositivo `/32` |

O roteamento criptográfico do WireGuard garante que um par só envia pacotes com origem dentro dos seus IPs permitidos. É a base contra falsificação de origem.

Não entram no estado desejado: site `desativado`; dispositivo `revogado`; dispositivo de pessoa `suspensa` ou com validade vencida. Site `pendente` (ainda sem handshake) entra normalmente: para pares, rotas e permissões (spec 004, RF-02), o que conta é o site não estar `desativado`.

### Rotas no hub

Para cada bloco efetivo de site que está no estado desejado (`pendente` ou `ativo`), uma rota pelo `cxvpn0`. O encaminhamento IPv4 (`net.ipv4.ip_forward=1`) é pré-requisito, garantido no provisionamento e verificado na inicialização.

### Reconciliação

1. Lê o banco e monta o estado desejado. É uma função pura, testável sem kernel.
2. Lê o estado atual (pares via `wgctrl`, rotas via `netlink`).
3. Calcula a diferença: pares a criar, alterar, remover; rotas a criar, remover.
4. Aplica a diferença. Nunca usa "substituir todos os pares".
5. Em seguida aciona o firewall (spec 004). Ordem ao **conceder**: par e rota primeiro, regra depois. Ordem ao **revogar**: regra primeiro, par depois.
6. Registra em log o resumo (quantos criados, alterados, removidos) e o tempo gasto. Falha vira log de erro, marca o `/healthz` como degradado e é tentada de novo no ciclo seguinte.

### Endereço público do hub

`public_endpoint` é o nome ou o endereço IP pelo qual sites e dispositivos alcançam o hub, sem porta (a porta é `listen_port`). É o único texto livre que entra no script RouterOS e na configuração de dispositivo fora de comentário; por isso tem formato fechado:

- **endereço IP:** IPv4 ou IPv6, sem zona (`%...`) e diferente do endereço não especificado (`0.0.0.0`, `::`); ou
- **nome de host:** até 253 caracteres, em rótulos separados por ponto; cada rótulo tem de 1 a 63 caracteres, só letras ASCII sem acento, dígitos e hífen, e não começa nem termina por hífen.

Qualquer outra coisa é recusada: espaço, aspas, ponto e vírgula, barra, `$`, colchetes, caractere de controle, porta junto do nome (`host:51820`).

A regra é uma só e é aplicada em três pontos, cada um sem confiar no anterior: na carga da configuração (RF-10) e nos dois geradores, antes de escreverem o valor (specs 005 e 006). A função que a aplica fica em `internal/core`, para os três usarem a mesma; ela é criada em tarefa própria de `core`, e até lá a configuração aplica a regra por conta própria.

### Casos de erro

| Situação | Comportamento |
|---|---|
| `public_endpoint` fora do formato | A configuração é recusada, com erro que aponta o campo |
| Interface `cxvpn0` não existe na inicialização | Cria, configura chave, porta, MTU e endereço |
| Interface existe com outra chave privada | Não sobrescreve; falha na inicialização com mensagem clara (protege contra troca acidental da chave do hub) |
| `hub.key` ausente e banco já com sites | Falha na inicialização: gerar chave nova invalidaria todos os sites. Orienta a restaurar o backup |
| Esgotamento de um bloco | Cadastro recusado com mensagem indicando o bloco esgotado |
| Falha de permissão (sem `CAP_NET_ADMIN`) | Falha na inicialização com instrução de correção |

## Interfaces e contratos

- Interfaces em `internal/core/`: `Allocator` (endereços), `TunnelController` (pares), `RouteController` (rotas), `DesiredState`. A leitura do estado dos pares (`TunnelStateReader`) é da spec 008.
- Configuração (`config.toml`, seção `[vpn]`): `interface`, `listen_port`, `mtu`, `supernet`, `hub_address`, `site_pool`, `device_pool`, `nat_pool`, `public_endpoint` (nome ou IP público do hub, sem porta; ADR 0007; formato em "Endereço público do hub").
- Banco: tabelas `sites`, `site_networks`, `devices` em [database/sqlite/](../database/sqlite/README.md).

## Dados

- IP de túnel e chave pública de cada par: no banco.
- Chave privada do hub: arquivo `/etc/cxnetvpn/hub.key`.
- Estado de handshake e contadores: lidos do kernel pelo monitor (spec 008); não são responsabilidade desta spec.
- Quarentena de IPs: tabela `address_quarantine` (IP e instante do fim).

### Valores gravados

Os nomes de modo e de estado entre crases, nesta e nas demais specs, são os rótulos em português que a tela mostra. No banco e no código vale o valor em inglês das constantes de `internal/core`, que as restrições do banco conferem. Os desta spec:

| Rótulo (specs e tela) | Valor gravado |
|---|---|
| modo `direto` | `direct` |
| modo `traduzido` | `translated` |
| site `pendente` | `pending` |
| site `ativo` | `active` |
| site `desativado` | `disabled` |
| dispositivo `ativo` | `active` |
| dispositivo `revogado` | `revoked` |
| pessoa `ativa` | `active` |
| pessoa `suspensa` | `suspended` |

## Critérios de aceite
- [ ] Teste de unidade: o alocador nunca devolve IP repetido, respeita os blocos e a quarentena de 12 meses.
- [ ] Teste de unidade com relógio simulado: o IP de um dispositivo revogado não é atribuído um segundo antes de completar 12 meses da revogação e pode ser atribuído no instante em que completa, com o dispositivo já expurgado ou ainda no cadastro; o IP de um site `desativado` nunca é atribuído a outro.
- [ ] Teste de unidade: duas redes de gerência `192.168.88.0/24` em sites diferentes — a segunda em modo `direto` é recusada; em modo `traduzido` recebe um /24 único do bloco de tradução.
- [ ] Teste de unidade: a função de estado desejado exclui site desativado, dispositivo revogado e pessoa com validade vencida, e inclui o site pendente (par e rotas).
- [ ] Teste: `public_endpoint` com espaço, aspas, ponto e vírgula, barra, quebra de linha, porta junto (`vpn.example.net:51820`), zona de IPv6 ou rótulo começando por hífen é recusado na carga da configuração; `vpn.example.net`, `192.0.2.10` e `2001:db8::10` são aceitos.
- [ ] Teste de rede simulada: após reiniciar o processo, o instante do último handshake dos pares não muda.
- [ ] Teste de rede simulada: um par adicionado à mão no kernel é removido no ciclo seguinte.
- [ ] Teste de rede simulada: um pacote com origem fora dos IPs permitidos do par é descartado.

## Fora de escopo
- IPv6 dentro dos túneis.
- Segundo hub e roteamento dinâmico.
- Renumeração dos blocos da VPN depois de haver sites.

## Decisões relacionadas
- [0002 — Hub WireGuard único em VPS Oracle](decisions/0002-hub-wireguard-unico-na-vps-oracle.md)
- [0004 — Endereçamento: rota direta ou tradução 1:1](decisions/0004-enderecamento-rota-direta-ou-traducao.md)
- [0007 — Endereço público do hub sem domínio definido](decisions/0007-endereco-publico-do-hub.md)
