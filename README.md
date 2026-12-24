# CxNetVPN

Acesso de gerência fora da banda para um provedor de internet.

Um hub WireGuard em uma VPS externa mantém os Mikrotiks (RouterOS 7) dos PoPs e das cidades conectados o tempo todo, por um link independente da fibra própria. A equipe interna e a consultoria de NOC entram pelo hub e alcançam as redes de gerência de cada site, mesmo com a fibra rompida. Um painel web cadastra sites e pessoas, gera scripts e configurações, aplica permissões, alerta quedas e guarda o histórico.

O repositório é público, mas não concede licença de uso: o software é de uso interno do provedor e todos os direitos são reservados.

## Estado

Em construção. O projeto está na Fase 0 (fundação) do [plano](specs/PLAN.md): ainda não há programa para instalar.

## Por onde começar

| Quero | Leia |
|---|---|
| Entender o que o sistema faz e por quê | [specs/000-visao-geral.md](specs/000-visao-geral.md) |
| Ver como ele é construído | [specs/001-arquitetura.md](specs/001-arquitetura.md) |
| Achar a especificação de um assunto | [specs/INDEX.md](specs/INDEX.md) |
| Saber por que uma decisão foi tomada | [specs/decisions/HISTORY.md](specs/decisions/HISTORY.md) |
| Acompanhar as fases de implementação | [specs/PLAN.md](specs/PLAN.md) |
| Preparar uma máquina de desenvolvimento | [docs/operacao/ambiente-de-desenvolvimento.md](docs/operacao/ambiente-de-desenvolvimento.md) |
| Trabalhar no código, como pessoa ou agente | [AGENTS.md](AGENTS.md) |

As especificações em `specs/` são a fonte da verdade. Toda mudança de comportamento começa por elas.

## Dados reais ficam fora

Endereços IP públicos, nomes de sites, chaves e qualquer dado da rede do provedor nunca entram neste repositório. Testes e exemplos usam os blocos de documentação (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) e nomes fictícios.
