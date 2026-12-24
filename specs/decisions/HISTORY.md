# Registro de decisões — índice

Consulte este índice antes de propor qualquer mudança de stack, arquitetura ou processo. Uma decisão aceita só é reaberta diante de um fato novo: cria-se uma nova ADR que substitui a anterior, e a anterior é marcada como "Substituída por nnnn". Toda ADR criada ou substituída é registrada aqui.

| Arquivo | Título | Status | Data | O que contém |
|---|---|---|---|---|
| [0001-decisoes-iniciais.md](0001-decisoes-iniciais.md) | Decisões iniciais | aceita; itens "repositório privado" e "licença" substituídos pela 0011 | 2026-12-24 | Decisões menores da entrevista: produto, acesso, painel, monitoramento, qualidade, infraestrutura; tópicos pulados por proporcionalidade (mensageria, cache, API pública, Docker, Prometheus, homologação) |
| [0002-hub-wireguard-unico-na-vps-oracle.md](0002-hub-wireguard-unico-na-vps-oracle.md) | Hub WireGuard único em VPS Oracle | aceita | 2026-12-24 | Topologia em estrela com um hub fora da rede do provedor; RTO de 1 h e RPO de 24 h; risco da conta gratuita |
| [0003-go-sqlite-monolito-systemd.md](0003-go-sqlite-monolito-systemd.md) | Go, SQLite, monólito e systemd | aceita | 2026-12-24 | Stack e forma de execução; por que não Python, Node, PostgreSQL, SPA ou Docker |
| [0004-enderecamento-rota-direta-ou-traducao.md](0004-enderecamento-rota-direta-ou-traducao.md) | Endereçamento: rota direta ou tradução 1:1 por site | **provisória** — rever após levantar as redes de gerência (Fase 5) | 2026-12-24 | Dois modos por rede de gerência para lidar com blocos repetidos entre sites |
| [0005-chaves-geradas-pelo-painel-nunca-guardadas.md](0005-chaves-geradas-pelo-painel-nunca-guardadas.md) | Chaves privadas geradas pelo painel e nunca guardadas | aceita | 2026-12-24 | Script de um passo com a chave privada; exibição única; risco de a chave trafegar no script |
| [0006-painel-https-publico-com-lista-de-ips.md](0006-painel-https-publico-com-lista-de-ips.md) | Painel HTTPS público com lista de IPs | aceita | 2026-12-24 | Exposição do painel e do SSH; acesso também pela VPN; recuperação ao ficar trancado |
| [0007-endereco-publico-do-hub.md](0007-endereco-publico-do-hub.md) | Endereço público do hub sem domínio definido | **provisória** — rever antes de passar do piloto (Fase 5) | 2026-12-24 | Endereço do hub como configuração; dois modos de certificado; risco de reconfigurar todos os sites |
| [0008-backup-buscado-por-servidor-do-provedor.md](0008-backup-buscado-por-servidor-do-provedor.md) | Backup buscado por servidor do provedor | aceita | 2026-12-24 | Backup diário cifrado com `age`; busca por SSH; risco de o destino estar inacessível em um rompimento |
| [0009-merge-automatico-por-agentes.md](0009-merge-automatico-por-agentes.md) | Merge automático por agentes com portão de fase | aceita | 2026-12-24 | Merge com CI verde e parecer do revisor; revisão humana por fase |
| [0010-agentes-na-vps-com-confirmacao.md](0010-agentes-na-vps-com-confirmacao.md) | Agentes na VPS só com confirmação; Mikrotiks só o humano | aceita | 2026-12-24 | Limites de execução dos agentes em produção |
| [0011-repositorio-publico-no-github.md](0011-repositorio-publico-no-github.md) | Repositório público no GitHub, sem licença de uso | aceita | 2026-12-24 | Por que o repositório deixou de ser privado; estado aplicado no GitHub; o que fica visível; regra de dados reais como principal barreira; PRs de terceiros; substitui dois itens da 0001 |
| [0012-modelos-por-papel.md](0012-modelos-por-papel.md) | Modelos por papel e limite de agentes simultâneos | aceita | 2026-12-24 | Claude Fable orquestra e revisa; Claude Opus 5.6 desenvolve; teto de 10 sub-agentes ao mesmo tempo |

## Decisões provisórias em aberto

| ADR | Gatilho de revisão | Onde está previsto |
|---|---|---|
| 0004 | Levantamento real das redes de gerência dos sites | PLAN, Fase 5, passo 8 |
| 0007 | Antes de conectar sites além do piloto | PLAN, Fase 5, passo 8 |

## Decisões em que o responsável escolheu diferente da recomendação técnica

Registradas para que o risco aceito fique visível: 0005 (chave do site gerada pelo painel), 0006 (painel público com lista de IPs), 0008 (backup em servidor próprio), 0009 (merge automático), 0010 (agentes na VPS com confirmação).

A 0011 (repositório público) contraria dois itens da 0001 e foi confirmada pelo responsável depois do aviso de que o desenho de segurança ficaria visível e de que a mudança não tem volta prática.
