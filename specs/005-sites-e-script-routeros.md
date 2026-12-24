# 005 — Sites e script RouterOS

Status: rascunho
Depende de: 001, 003, 004

## Contexto

Um site é um PoP ou uma cidade com um Mikrotik de gerência (RouterOS 7) que mantém um túnel permanente com o hub. Incluir um site deve levar menos de 15 minutos e não exigir conhecimento de WireGuard: cadastra-se o site no painel, copia-se o script gerado e cola-se no terminal do Mikrotik.

## Requisitos

- RF-01: Admin cadastra, edita, desativa, reativa e remove sites. Campos: nome, descrição, localidade, tipo de saída independente (texto livre, ex.: "link do provedor X"), grupos de sites.
- RF-02: cada site tem uma ou mais **redes de gerência**: bloco real, modo (`direto` ou `traduzido`), descrição. Validação de conflito conforme a spec 003.
- RF-03: cada site tem zero ou mais **equipamentos**: nome, IP real (dentro de uma rede de gerência do site), tipo (texto), observação. O painel mostra também o **IP na VPN**, pelo qual o equipamento é alcançado a partir do hub e dos dispositivos. Ele não é gravado: é derivado da rede de gerência do site que contém o IP real.
  - Rede em modo `direto`: o IP na VPN é o próprio IP real.
  - Rede em modo `traduzido`: é o endereço do bloco atribuído que ocupa a mesma posição que o IP real ocupa no bloco real (mesmos bits de host; é a tradução 1:1 que o Mikrotik faz). Exemplo: bloco real `192.168.88.0/24`, bloco atribuído `10.254.7.0/24`, IP real `192.168.88.10`, IP na VPN `10.254.7.10`.
  - A conta é uma só para o painel (tela do equipamento) e para o teste de alcance (spec 008): fica em uma função de `internal/core`, criada em tarefa própria de `core` antes das tarefas que a usam. Nenhum pacote refaz a conta por conta própria.
- RF-04: Admin gerencia **grupos de sites** (nome, descrição, membros).
- RF-05: ao criar um site, ou ao pedir "gerar novo script", o sistema gera um par de chaves WireGuard, grava só a chave pública e exibe o script RouterOS completo **uma única vez** (ADR 0005).
- RF-06: gerar novo script para um site existente troca a chave pública gravada. O túnel antigo para de funcionar no ciclo seguinte do reconciliador. A tela pede confirmação e explica a consequência.
- RF-07: o script é **idempotente**: colar duas vezes, ou colar um script novo sobre um antigo, deixa o Mikrotik no estado correto, sem duplicar itens.
- RF-08: o script só cria, altera e remove itens marcados com o comentário `CxNetVPN`. Não toca em mais nada do roteador.
- RF-09: cada site tem a opção **mascarar origem** (padrão: ligada). Ligada, o Mikrotik troca a origem do tráfego vindo da VPN pelo próprio endereço na rede de gerência, de modo que os equipamentos respondam mesmo que o Mikrotik não seja o gateway padrão deles.
- RF-10: estados do site: `pendente` (criado, nunca conectou), `ativo`, `desativado`. A passagem de `pendente` para `ativo` acontece no primeiro handshake.
- RF-11: a tela do site mostra: estado, conectado ou não, último handshake, IP público de origem, tráfego, redes, equipamentos, grupos, e o roteiro "como conectar este site".
- RF-12: o painel oferece um **script de remoção**, que apaga do Mikrotik tudo o que tem o comentário `CxNetVPN`. Ele não contém segredo e pode ser exibido sempre.
- RNF-01: nome de site e descrições aceitam somente letras (inclusive acentuadas), dígitos, espaço, ponto, hífen e sublinhado, com até 64 caracteres. No script, o nome vai apenas em comentário e passa por conversão para ASCII seguro (ameaça A7). É o único texto do cadastro que entra no script: descrição, localidade, saída independente e descrição de rede não entram, nem em comentário.
- RNF-02: a página do script é servida com `Cache-Control: no-store`, e a chave privada não aparece em log, auditoria ou banco.
- RNF-03: o endereço público do hub (`public_endpoint`) é o único texto livre que o script leva fora de comentário. O gerador confere, antes de escrever, que ele atende ao formato da spec 003 ("Endereço público do hub") e devolve erro, sem gerar script, se não atender. O gerador não confia que a configuração já validou o valor (ameaça A7).

## Comportamento

### Fluxo de inclusão de um site

1. Admin cria o site, informa as redes de gerência e os grupos.
2. O sistema atribui o IP de túnel, resolve os blocos efetivos, gera as chaves e mostra o script com um botão "copiar" e o aviso de que ele não será mostrado de novo.
3. Admin (ou quem estiver no local) cola o script no terminal do Mikrotik.
4. Em até 30 segundos o site aparece como conectado. O painel mostra o resultado na própria tela (atualização automática por HTMX).
5. Admin cadastra os equipamentos e roda o teste de alcance (spec 008).

Se o script for perdido antes de colar, usa-se "gerar novo script".

### Conteúdo do script

O script gerado, nesta ordem:

1. Remove itens anteriores com comentário `CxNetVPN` (interface WireGuard, par, endereço, rotas, regras de firewall e de NAT).
2. Cria a interface WireGuard `cxvpn` com a chave privada, MTU do hub e porta local padrão.
3. Cria o par do hub: chave pública do hub, endereço público do hub (`public_endpoint`) e porta (`listen_port`), IPs permitidos = super-rede da VPN, `persistent-keepalive` de 25 segundos.
4. Atribui o IP de túnel do site à interface.
5. Cria a rota para a super-rede da VPN pela interface.
6. Regras de firewall, posicionadas antes das regras existentes:
   - entrada: aceita tráfego vindo de `cxvpn` com origem na super-rede da VPN (acesso ao próprio Mikrotik);
   - encaminhamento: aceita tráfego de `cxvpn` para cada rede de gerência do site, e as respostas.
7. Para cada rede em modo `traduzido`: regra de tradução de destino 1:1 (`netmap`) do bloco atribuído para o bloco real.
8. Se mascarar origem estiver ligado: regra de tradução de origem (`masquerade`) para tráfego vindo da super-rede da VPN com destino às redes de gerência.
9. Imprime uma linha final de confirmação com o nome do site.

O texto exato dos comandos RouterOS é definido na implementação e fixado por arquivos de referência. Ele é validado em um Mikrotik real durante o piloto (Fase 5 do PLAN) antes de ser considerado estável; qualquer ajuste volta para os arquivos de referência.

### Casos de erro e bordas

| Situação | Comportamento |
|---|---|
| Rede de gerência em conflito | Cadastro recusado; mensagem aponta o site conflitante e sugere o modo `traduzido` |
| Equipamento com IP fora das redes do site | Recusado |
| Remover site com histórico | Remoção lógica: sai do estado desejado na hora; registros de histórico permanecem por 12 meses |
| Editar redes de um site ativo | Permitido; o painel avisa que é preciso gerar e colar um novo script para o Mikrotik refletir a mudança, e marca o site como "script desatualizado" até o próximo "gerar novo script" |
| Mudança do endereço público do hub | Todos os sites ficam "script desatualizado" (ADR 0007) |
| Site `pendente` há mais de 7 dias | Destacado no painel como pendência. Os 7 dias contam do instante de criação do site, gravado na coluna `created_at` de `sites`; "gerar novo script" não reinicia a contagem. É dado só do painel (banco e tela): não faz parte de `core.Site`, porque a rede não o usa |

## Interfaces e contratos

- Telas (papel mínimo): lista de sites (Operador), detalhe do site (Operador), criar/editar/desativar/remover e gerar script (Admin), grupos de sites (Admin).
- Interface em `internal/core/`: `ScriptGenerator` (`Generate(SiteScriptInput) (string, error)`), em que a entrada usa tipos fortes e a chave privada é um parâmetro que nunca é guardado. Hoje a entrada leva as redes como `SiteNetwork`, que inclui a descrição da rede; o gerador a ignora (RNF-01). Trocar esse campo por um tipo sem texto livre é mudança de `core`, a avaliar em tarefa própria.
- Os modos e estados entre crases (`direto`, `traduzido`, `pendente`, `ativo`, `desativado`) são rótulos de tela; os valores gravados, em inglês, estão na spec 003 ("Valores gravados").
- Arquivos de referência: `internal/routeros/testdata/*.rsc`, com dados fictícios (blocos de documentação).
- Banco: `sites`, `site_networks`, `equipments`, `site_groups`, `site_group_members` em [database/sqlite/](../database/sqlite/README.md).

## Dados

- Dono: monólito. Retenção: enquanto o site existir; site removido mantém identificação mínima (nome, IP de túnel) por 12 meses para o histórico.
- Chave privada do site: nunca gravada.

## Critérios de aceite
- [ ] Teste com arquivo de referência: script para site com uma rede `direto`, com mascaramento.
- [ ] Teste com arquivo de referência: script para site com uma rede `direto` e uma `traduzido`, sem mascaramento.
- [ ] Teste de unidade: nomes com aspas, ponto e vírgula, quebra de linha, `$`, `[` e `]` são recusados no cadastro e, se forçados na entrada do gerador, não aparecem fora de comentário.
- [ ] Teste de unidade: com endereço público do hub contendo espaço, aspas, ponto e vírgula, quebra de linha, `$`, `[`, porta junto ou zona de IPv6, o gerador devolve erro e nenhum texto; com `vpn.example.net`, `192.0.2.10` e `2001:db8::10`, gera o script.
- [ ] Teste de unidade: a descrição de uma rede de gerência, com qualquer conteúdo, não aparece em nenhuma linha do script.
- [ ] Teste de unidade: o IP na VPN de um equipamento é o IP real em rede `direto` e o endereço de mesma posição no bloco atribuído em rede `traduzido` (casos com /24 e com /30).
- [ ] Teste: um site `pendente` criado há 7 dias e 1 minuto aparece como pendência; criado há 6 dias e 23 horas, não; gerar novo script não muda o resultado.
- [ ] Teste: a chave privada gerada não aparece em nenhuma linha de log, em nenhuma tabela do banco nem no registro de auditoria.
- [ ] Teste: "gerar novo script" troca a chave pública e o par antigo sai do estado desejado.
- [ ] Teste de rede simulada: um "site" simulado em namespace, configurado com os mesmos parâmetros do script, estabelece túnel e responde pelo bloco traduzido.
- [ ] Piloto: o script colado em um Mikrotik real RouterOS 7 conecta, e colado uma segunda vez não duplica itens.

## Fora de escopo
- Aplicar o script no Mikrotik automaticamente (API do RouterOS, SSH).
- Gerenciar qualquer outra configuração do Mikrotik.
- RouterOS 6.
- Dois túneis por site (segundo hub).

## Decisões relacionadas
- [0004 — Endereçamento: rota direta ou tradução 1:1](decisions/0004-enderecamento-rota-direta-ou-traducao.md)
- [0005 — Chaves privadas geradas pelo painel e nunca guardadas](decisions/0005-chaves-geradas-pelo-painel-nunca-guardadas.md)
- [0007 — Endereço público do hub sem domínio definido](decisions/0007-endereco-publico-do-hub.md)
- [0010 — Agentes na VPS só com confirmação](decisions/0010-agentes-na-vps-com-confirmacao.md)
