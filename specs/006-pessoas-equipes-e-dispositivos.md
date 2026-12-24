# 006 — Pessoas, equipes e dispositivos

Status: rascunho
Depende de: 001, 003, 004

## Contexto

Até 10 pessoas, da equipe interna e da consultoria de NOC, usam a VPN. Cada pessoa tem credencial própria, por aparelho, e o acesso vem da equipe a que pertence. Quando alguém sai, revoga-se só aquela pessoa.

## Requisitos

- RF-01: Admin gerencia **equipes**: nome, descrição, grupos de sites a que a equipe tem acesso.
- RF-02: Admin gerencia **pessoas**: nome, e-mail (único), equipe (exatamente uma), validade opcional (data e hora), observação, papel no painel (`nenhum`, `operador`, `admin`).
- RF-03: estados da pessoa: `ativa` ou `suspensa`. Além disso, uma pessoa com validade vencida fica sem acesso à VPN, sem mudar de estado, e aparece como "vencida".
- RF-04: cada pessoa tem até 3 **dispositivos** (limite configurável). Campos: nome (ex.: "notebook"), chave pública, IP de túnel, estado (`ativo`, `revogado`).
- RF-05: ao criar um dispositivo, o sistema gera o par de chaves, grava só a chave pública e exibe **uma única vez** a configuração WireGuard como texto, arquivo para baixar e QR code (ADR 0005).
- RF-06: revogar um dispositivo é imediato e definitivo. Para voltar, cria-se outro. Suspender uma pessoa tira o acesso de todos os dispositivos dela e é reversível.
- RF-07: remover uma pessoa revoga todos os dispositivos, encerra as sessões do painel e apaga nome e e-mail, mantendo um identificador neutro no histórico e na auditoria.
- RF-08: o painel exibe, a qualquer momento, a **configuração sem chave** de um dispositivo: tudo igual, com a linha da chave privada substituída por um marcador. Serve para atualizar as redes no cliente quando as permissões mudam.
- RF-09: quando as permissões efetivas de um dispositivo mudam depois que a configuração foi entregue, o dispositivo fica marcado como "configuração desatualizada" até um Admin marcar como atualizada ou gerar um dispositivo novo.
- RF-10: a tela da pessoa mostra equipe, sites alcançados e por quê (spec 004), dispositivos, quem está conectado, último acesso e validade.
- RF-11: pessoas com validade a vencer em 7 dias aparecem destacadas no painel.
- RNF-01: revogação e suspensão surtem efeito em até 5 segundos (spec 004).
- RNF-02: nomes de pessoa, equipe e dispositivo: até 64 caracteres, mesma lista de caracteres permitidos dos sites (spec 005).
- RNF-03: a página que exibe a configuração com a chave é servida com `Cache-Control: no-store`; a chave privada não aparece em log, auditoria ou banco.
- RNF-04: o endereço público do hub (`public_endpoint`) é o único texto livre da configuração de dispositivo. O gerador confere, antes de escrever, que ele atende ao formato da spec 003 ("Endereço público do hub") e devolve erro, sem gerar configuração nem QR, se não atender. O gerador não confia que a configuração do hub já validou o valor (ameaça A7).

## Comportamento

### Configuração do dispositivo

```
[Interface]
PrivateKey = <chave privada, exibida uma única vez>
Address = <IP de túnel do dispositivo>/32
MTU = <MTU do hub>

[Peer]
PublicKey = <chave pública do hub>
Endpoint = <endereço público do hub>:<porta>
AllowedIPs = <IP do hub na VPN>/32, <IP de túnel e blocos efetivos dos sites permitidos>
PersistentKeepalive = 25
```

- **Só as redes de gerência permitidas passam pela VPN.** A internet da pessoa segue pelo caminho normal. Não se configura DNS.
- Os blocos em `AllowedIPs` são agregados quando possível, para manter a lista curta.
- Um dispositivo de pessoa sem nenhum site permitido recebe só o IP do hub.
- Em `Endpoint`, o endereço é o `public_endpoint` e a porta é o `listen_port` do hub (spec 003). Endereço IPv6 vai entre colchetes, como o formato do WireGuard exige.

### Fluxo de inclusão de uma pessoa

1. Admin cria a pessoa e escolhe a equipe.
2. Admin cria o primeiro dispositivo. A tela mostra texto, botão de baixar e QR, com o aviso de exibição única.
3. Admin entrega a configuração por canal seguro, de preferência o QR lido direto da tela ou o arquivo entregue em mãos. A documentação de uso orienta a não enviar por e-mail nem por grupo.
4. A pessoa importa no cliente WireGuard oficial e conecta.

### Mudança de permissão

Mudar os grupos de uma equipe, os sites de um grupo ou a equipe de uma pessoa altera o firewall em até 5 segundos. Se o resultado **reduz** o acesso, não há mais nada a fazer. Se **amplia**, os dispositivos afetados ficam "configuração desatualizada", porque o cliente ainda não envia as novas redes pelo túnel; a pessoa atualiza a linha `AllowedIPs` a partir da configuração sem chave.

### Validade

- Vencida a validade, o reconciliador tira os dispositivos da pessoa do estado desejado no ciclo seguinte (até 60 segundos) e registra em auditoria.
- Prorrogar ou remover a validade devolve o acesso sem gerar novas chaves.
- A validade não afeta o login no painel de quem tem papel; para isso usa-se suspender.

### Casos de erro e bordas

| Situação | Comportamento |
|---|---|
| Quarto dispositivo | Recusado, com orientação de revogar um existente |
| E-mail repetido | Recusado |
| Remover a equipe de uma pessoa | Não permitido; toda pessoa tem uma equipe. Mover para outra equipe é permitido |
| Remover equipe com pessoas | Recusado até mover as pessoas |
| Suspender ou remover o último Admin | Recusado |
| Admin alterando o próprio papel para menor | Recusado se for o último Admin |

## Interfaces e contratos

- Telas (papel mínimo): lista e detalhe de pessoas e equipes (Operador, somente leitura); criar, editar, suspender, remover, criar e revogar dispositivo, configuração sem chave (Admin).
- Interface em `internal/core/`: `ClientConfigGenerator` (`Generate(DeviceConfigInput) (texto, QR PNG, error)`).
- Arquivos de referência: `internal/clientconf/testdata/*.conf`, com dados fictícios.
- Banco: `teams`, `team_site_groups`, `people`, `devices` em [database/sqlite/](../database/sqlite/README.md).
- Os estados e papéis entre crases são rótulos de tela. No banco e no código vale o valor em inglês das constantes de `internal/core` (convenção na spec 003, "Valores gravados"): pessoa `ativa` = `active`, `suspensa` = `suspended`; dispositivo `ativo` = `active`, `revogado` = `revoked`; papel `nenhum` = `none`, `operador` = `operator`, `admin` = `admin`. "Vencida" não é estado gravado: é derivado da validade.

## Dados

- Dados pessoais: nome, e-mail e, opcionalmente, observação. Base legal: execução do trabalho e segurança da rede. Remoção a pedido conforme RF-07.
- Dispositivo revogado: mantido por 12 meses para o histórico; depois, expurgado. O IP de túnel dele fica em quarentena por 12 meses contados da revogação, não do expurgo (spec 003, "Plano de endereços").
- Chave privada do dispositivo: nunca gravada.

## Critérios de aceite
- [ ] Teste com arquivo de referência: configuração de dispositivo com dois sites permitidos, um `direto` e um `traduzido`.
- [ ] Teste: a configuração sem chave é idêntica à completa, exceto pela linha da chave.
- [ ] Teste: a chave privada gerada não aparece em log, banco ou auditoria.
- [ ] Teste de unidade: com endereço público do hub contendo espaço, aspas, quebra de linha, porta junto ou zona de IPv6, o gerador devolve erro, sem texto e sem QR; com `2001:db8::10`, a linha sai como `Endpoint = [2001:db8::10]:<porta>`.
- [ ] Teste: o quarto dispositivo é recusado; remover ou suspender o último Admin é recusado.
- [ ] Teste: ampliar o acesso de uma equipe marca os dispositivos afetados como desatualizados; reduzir não marca.
- [ ] Teste: remover uma pessoa apaga nome e e-mail e preserva o histórico com identificador neutro.
- [ ] Teste de rede simulada: dispositivo de pessoa suspensa perde o acesso em até 5 segundos e o recupera ao reativar.
- [ ] Teste de rede simulada: validade vencida tira o acesso em até 60 segundos.

## Fora de escopo
- Autoatendimento (a pessoa gerar ou revogar os próprios dispositivos).
- Pessoa em mais de uma equipe.
- Integração com diretório de usuários externo.
- Envio automático da configuração por e-mail ou mensagem.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0005 — Chaves privadas geradas pelo painel e nunca guardadas](decisions/0005-chaves-geradas-pelo-painel-nunca-guardadas.md)
