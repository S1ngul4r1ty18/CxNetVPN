# 0003 — Go, SQLite, monólito e systemd

Status: aceita
Data: 2026-12-24

## Contexto

O sistema de gestão roda na mesma VPS do hub, com 1 OCPU e 1 GB de RAM, precisa controlar o WireGuard e o firewall do Linux, e será mantido por uma pessoa com agentes de IA. O volume é pequeno: até 50 sites, 10 pessoas e 12 meses de histórico.

## Decisão

- **Monólito único:** um processo com painel, tarefas de fundo e CLI, ao lado do WireGuard do kernel.
- **Linguagem Go:** binário estático único (`linux/amd64`, sem CGO), versão estável mais recente fixada em `go.mod`.
- **SQLite** como banco, em Go puro (`modernc.org/sqlite`), modo WAL.
- **Páginas geradas no servidor** com `html/template` e HTMX; sem aplicação de frontend separada.
- **Serviço systemd nativo** em produção, com usuário sem privilégio de root, capacidades de rede e restrições do systemd. Sem Docker.
- **HTTPS servido pelo próprio binário**, sem servidor web à frente.
- **Firewall por carga atômica** do conjunto de regras completo no nftables.

## Alternativas consideradas

- **Python (FastAPI) ou TypeScript (Node):** cobertos pelas skills instaladas, mas consomem de 100 a 150 MB, dependem de ambiente no servidor e controlariam WireGuard e firewall chamando comandos.
- **PostgreSQL:** mais recursos, porém 150 MB ou mais de RAM e um serviço a mais para instalar, atualizar e restaurar.
- **Arquivos YAML/JSON:** ruins para histórico e consultas.
- **SPA em React ou Vue com API JSON:** dobraria código, build e testes para um painel de até 10 usuários.
- **Docker Compose:** o container precisaria de rede do host e privilégios de rede, perdendo boa parte do isolamento, e o Docker consome cerca de 100 MB.
- **API e painel separados, ou vários serviços:** desproporcional ao porte.

## Consequências

- Deploy é trocar um arquivo; reverter é voltar o arquivo e a cópia do banco.
- Backup é uma cópia consistente de um arquivo.
- Sem `openapi.yaml`, `docker-compose.yml` nem `.env` (ADR 0001).
- As skills instaladas são voltadas a Node e Python: os agentes usam os princípios e adaptam os exemplos para Go.
- SQLite admite um escritor por vez: suficiente para este volume. Gatilho para rever: mais de uma instância do sistema, ou contenção de escrita medida.
- O processo precisa de `CAP_NET_ADMIN`; o isolamento vem das restrições do systemd (spec 010).
