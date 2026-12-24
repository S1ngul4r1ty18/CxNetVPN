# 000 — Visão geral

Status: aprovada
Depende de: —

## Contexto

Somos um provedor de internet que atende algumas cidades e mantém diversos PoPs em localidades remotas. Dois problemas motivam o projeto:

- Nos PoPs com DWDM e outros equipamentos de transporte, a gerência é feita por roteadores Mikrotik locais, e o acesso a ela depende da própria rede.
- As cidades são interligadas por fibra. Quando a fibra rompe, o acesso de gerência à cidade isolada fica difícil, e hoje a saída é manter um servidor VPN em cada cidade.

Uma consultoria presta serviços de NOC e de configuração e precisa do mesmo acesso, com controle.

O CxNetVPN substitui os servidores VPN espalhados por um único hub WireGuard fora da rede do provedor (VPS Oracle Always Free). Cada Mikrotik de gerência mantém um túnel permanente com o hub por um link independente da fibra própria. Pessoas autorizadas entram pelo hub e alcançam as redes de gerência dos sites.

## Usuários

| Quem | Quantos | O que faz |
|---|---|---|
| Equipe interna do provedor | parte das até 10 pessoas | Usa a VPN no dia a dia; alguns administram o painel |
| Consultoria de NOC | parte das até 10 pessoas | Usa a VPN para operar e configurar; pode ter visão restrita a grupos de sites |
| Administrador do painel (Admin) | 1 a 3 | Cadastra sites, pessoas, equipes e permissões |
| Operador do painel | conforme necessidade | Consulta status e histórico, roda teste de alcance |

## Objetivos e medida de sucesso

- OBJ-01: alcançar a gerência de qualquer site conectado mesmo com a fibra própria rompida, desde que o link independente do site esteja no ar.
- OBJ-02: incluir um site novo em até 15 minutos (cadastro, script, colar no Mikrotik, túnel ativo).
- OBJ-03: revogar o acesso de uma pessoa ou de um dispositivo em até 1 minuto, sem afetar os demais.
- OBJ-04: saber em até 10 minutos que um site perdeu o túnel.
- OBJ-05: eliminar a necessidade de um servidor VPN por cidade.

## Requisitos

### Funcionais (visão de produto; o detalhe está nas specs 003 a 010)
- RF-01: cadastrar sites, suas redes de gerência e seus equipamentos.
- RF-02: gerar o script RouterOS 7 pronto para colar, que conecta o Mikrotik ao hub.
- RF-03: cadastrar pessoas, organizadas em equipes, com até 3 dispositivos cada, uma chave por dispositivo.
- RF-04: dar acesso por equipe a grupos de sites; a permissão vale para todas as redes de gerência do site.
- RF-05: revogar pessoa ou dispositivo individualmente; validade opcional por pessoa.
- RF-06: mostrar quem está conectado (sites e dispositivos).
- RF-07: alertar no Telegram quando um site fica offline por 5 minutos e quando volta.
- RF-08: guardar e consultar o histórico de conexões.
- RF-09: testar sob demanda o alcance dos equipamentos de gerência cadastrados.
- RF-10: registrar as ações administrativas (auditoria).

### Não funcionais
- RNF-01: até 50 sites e 30 dispositivos de pessoas (10 pessoas × 3) no mesmo hub.
- RNF-02: o hub inteiro (sistema operacional, WireGuard, CxNetVPN) roda em 1 OCPU e 1 GB de RAM; o processo do CxNetVPN usa no máximo 150 MB de RAM em regime.
- RNF-03: hub único. Reconstrução completa em até 1 hora (RTO) com perda máxima de 24 horas de dados (RPO).
- RNF-04: reiniciar ou atualizar o CxNetVPN não derruba túneis estabelecidos.
- RNF-05: histórico de conexões, auditoria e alertas retidos por 12 meses, com expurgo automático diário. Logs do sistema retidos por 30 dias.
- RNF-06: interface, documentação e mensagens em português do Brasil.
- RNF-07: dados pessoais limitados a nome e contato (e-mail, e opcionalmente usuário do Telegram) das pessoas cadastradas.
- RNF-08: todo Mikrotik conectado roda RouterOS 7.

## Escopo

### MVP
Núcleo (RF-01 a RF-06) mais alerta de site offline (RF-07), histórico de conexões (RF-08), teste de alcance (RF-09) e auditoria (RF-10).

### Depois do MVP (não planejado ainda)
- Segundo hub em outro provedor.
- Teste de alcance periódico.
- Outros canais de alerta além do Telegram.

## Fora de escopo
- Tráfego entre sites e tráfego de clientes pelo hub.
- Segundo hub (o endereçamento já nasce preparado; ver spec 003).
- RouterOS 6 e outros protocolos de VPN.
- Substituir o sistema de monitoramento existente do NOC.
- Configurar os Mikrotiks além do necessário para o túnel.
- Autoatendimento: pessoas sem papel no painel não fazem login nele.

## Restrições
- Prazo: sem data fixa. Entregas por fase, cada uma utilizável, com piloto de 2 a 3 sites antes dos demais.
- Equipe: uma pessoa dirigindo e revisando; implementação por agentes de IA (Claude Code).
- Infraestrutura: VPS Oracle Always Free VM.Standard.E2.1.Micro (1 OCPU x86, 1 GB RAM, 0,48 Gbps).
- Pré-requisito de cada site: saída para a internet independente da fibra própria (link de outro provedor ou redundância local).
- Custo: nenhum serviço pago sem aprovação do humano.

## Critérios de aceite
- [ ] Um site-piloto real conecta ao hub usando apenas o script gerado.
- [ ] Uma pessoa com permissão alcança um equipamento de gerência do site-piloto pela VPN; uma pessoa sem permissão não alcança.
- [ ] Desligar o link do site-piloto gera alerta no Telegram em até 10 minutos, e religar gera o alerta de retorno.
- [ ] O ensaio de reconstrução do hub a partir do backup termina em até 1 hora.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
- [0002 — Hub WireGuard único em VPS Oracle](decisions/0002-hub-wireguard-unico-na-vps-oracle.md)
