# Rede simulada

Os testes que precisam do kernel de verdade (WireGuard, rotas, nftables) rodam em uma rede montada com network namespaces do Linux, dentro da própria máquina. O utilitário fica em `test/netns/`; os requisitos estão na [spec 011](../../specs/011-verificacao-e-ci.md) (RF-16 a RF-18).

## Como rodar

```sh
sudo -E go test -tags netns ./test/netns/...
```

Sem ser root, este compila com o seu usuário e só executa o teste com privilégio. Use-o também onde o `sudo` não acha o `go` (o `PATH` do `sudo` costuma ser outro):

```sh
go test -tags netns -exec 'sudo -n -E' ./test/netns/...
```

- Sem a marca `netns` nada disso é compilado: `go test ./...` não monta rede nenhuma.
- **Sem root, os testes se declaram pulados**, com o motivo (visível com `-v`), e o `go test` sai com sucesso. Quem precisa que a falta de privilégio seja falha, como o `make verify-full` e o CI, deve conferir `sudo -n true` antes.
- **Com root, nada é pulado:** comando ou módulo do kernel que falte faz o teste falhar.
- Só existe uma rede simulada por vez na máquina. Outro teste ou processo que queira montar a sua espera a vez, então o prazo do `go test` (`-timeout`) conta também essa espera.

## O que o ambiente precisa ter

| Item | Para quê | Pacote no Debian e no Ubuntu |
|---|---|---|
| Linux em amd64 ou arm64 | Network namespaces | — |
| Root de verdade (`CAP_NET_ADMIN` e `CAP_SYS_ADMIN`) | Criar namespaces e interfaces | — |
| Módulo `wireguard` do kernel, carregado ou carregável | Túneis | Já vem no kernel |
| `ip` | Namespaces, interfaces e rotas | `iproute2` |
| `wg` | Chaves, pares e handshake | `wireguard-tools` |
| `nft` | Regras dentro dos namespaces e comparação da rede da máquina | `nftables` |
| `ping` | Alcance por ICMP | `iputils-ping` |
| `sysctl` | Encaminhamento dentro dos namespaces | `procps` |

Para conferir o módulo: `sudo modprobe wireguard && lsmod | grep wireguard`. Em um container comum isto não roda, por falta de privilégio.

## A rede montada

```
                       cxt-internet
        192.0.2.0/30  /     |      \  203.0.113.0/30 ...
                     /      |       \
              cxt-hub       |        cxt-device1, cxt-device2 ...
                            |  198.51.100.0/30 ...
                  cxt-site1, cxt-site2 ...
                            |  10.254.N.0/24 (rede de gerência)
                  cxt-equip1, cxt-equip2 ...
```

- Cada quadro é um namespace. Cada ligação é um par de interfaces virtuais criado já dentro dos dois namespaces.
- Em cada ligação com a internet, o primeiro endereço é o da internet e o segundo é o do nó: o hub é `192.0.2.2`, o site 1 é `198.51.100.2`, o site 2 é `198.51.100.6`, o dispositivo 1 é `203.0.113.2`.
- Na rede de gerência, o roteador do site tem o primeiro endereço e o equipamento, o segundo. O equipamento responde a ICMP e, na porta TCP 8080, devolve o que receber.
- A internet simulada não tem rota para as redes de gerência nem para a VPN: só se chega a elas por túnel.
- Os túneis não vêm prontos. Quem escreve o teste os cria, com `AddWireGuard`, `SetPeer` e `AddRoute`.
- Só são aceitos endereços dos blocos de documentação e dos blocos padrão da VPN (`10.255.0.0/16` e `10.254.0.0/16`). As redes de gerência podem se repetir entre sites, para testar o modo traduzido.

## Como usar em um teste

O arquivo de teste precisa da marca `//go:build linux && netns`.

```go
lab := netns.New(t, netns.Options{Sites: 2, Devices: 1})
device, site := lab.Devices[0], lab.Sites[0]

if !device.ReachesICMP(lab.Hub.Addr, 10*time.Second) {
	t.Error("o dispositivo não alcança o hub")
}
target := netip.AddrPortFrom(site.Equipment.Addr, netns.EquipmentPort)
if device.ReachesTCP(target, 2*time.Second) {
	t.Error("o equipamento respondeu sem túnel")
}
```

| Função | Para quê |
|---|---|
| `Node.AddWireGuard`, `WireGuard.SetPeer`, `WireGuard.LastHandshake` | Interface do kernel com chave gerada na hora, pares e instante do último handshake |
| `Node.AddAddress`, `Node.AddRoute` | Endereços e rotas |
| `Node.Run`, `Node.RunInput` | Executar um comando dentro do nó, sem shell |
| `Node.Do` | Executar código Go dentro do nó, para quem usa netlink, `wgctrl` ou soquetes |
| `Node.ReachesICMP`, `Node.ReachesICMPFrom`, `Node.ReachesTCP` | Alcance com tempo limite; voltam assim que alcançam |
| `Node.ListenTCP`, `Node.DialTCP` | Porta TCP e conexão que fica aberta |

Chave privada só entra em um comando pela entrada padrão (`RunInput`), que não aparece em mensagem de erro; os argumentos aparecem.

## Limpeza

Tudo o que é criado começa por `cxt-` e vive dentro de namespaces com esse prefixo. Nenhuma interface, rota, regra ou `sysctl` do namespace inicial da máquina é alterada, e um teste confere isso.

| Como o teste terminou | O que acontece |
|---|---|
| Passou, falhou ou entrou em pânico | A rede é desmontada ao fim do teste |
| Ctrl-C, `SIGTERM` ou `SIGHUP` | A rede é desmontada e o processo termina pelo sinal |
| Prazo do `go test` para vencer | A rede é desmontada um pouco antes, e o teste falha |
| `SIGKILL`, falta de memória, pânico em outra goroutine | A rede sobra; a próxima execução a remove antes de começar |

A remoção de sobras encerra os processos que estiverem dentro de namespaces `cxt-` e apaga esses namespaces. Não use o prefixo para outra coisa.

O `ip netns` mantém a pasta `/run/netns` montada depois do primeiro uso, vazia. É o comportamento normal dele.

## Depurar um namespace que sobrou

```sh
ip netns list | grep '^cxt-'                    # o que sobrou
sudo ip netns pids cxt-hub                      # processos presos nele
sudo ip -n cxt-hub -br addr                     # endereços
sudo ip -n cxt-hub route                        # rotas
sudo ip netns exec cxt-hub wg show              # túneis (não mostra a chave privada)
sudo ip netns exec cxt-hub nft list ruleset     # firewall
sudo ip netns exec cxt-hub ping -c 1 192.0.2.1  # alcance até a internet simulada
```

Para manter uma rede de pé e olhar com calma, ponha uma espera longa (`time.Sleep`) no ponto de interesse do teste, sem commitar, e use os comandos acima em outro terminal. Um Ctrl-C no teste desmonta tudo.

Para remover à mão, rode de novo qualquer teste de rede simulada ou, namespace por namespace:

```sh
sudo ip netns delete cxt-hub
```

Nunca use `ip -all netns delete`, `nft flush ruleset` nem equivalentes: atingiriam o que não é da rede simulada.

## Problemas comuns

| Mensagem | Causa |
|---|---|
| `rede simulada exige root` | Rodou sem privilégio; veja "Como rodar" |
| `Unknown device type` ao criar a interface | O kernel não tem o módulo `wireguard` |
| `outra rede simulada está em uso` | Outro processo segura a vez, ou o mesmo teste chamou `New` duas vezes |
| `mudou no namespace inicial` | Algo mexeu na rede da máquina durante o teste. Pode ser outro programa, como o Docker ao iniciar um container: rode de novo antes de investigar |
