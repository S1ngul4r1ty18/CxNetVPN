# Banco de dados — SQLite

Dono: implementador-painel. Fonte da verdade do comportamento: as specs em `../../specs/`. Este arquivo descreve o esquema e as regras de migration.

## Arquivo e modo

- Produção: `/var/lib/cxnetvpn/cxnetvpn.db`. Desenvolvimento: `./tmp/cxnetvpn.db`.
- `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
- Uma conexão de escrita; leituras concorrentes. A CLI usa o mesmo arquivo.
- Toda consulta usa parâmetros. Nenhum SQL é montado por concatenação com entrada de usuário.

## Migrations

- Ficam em `./migrations/`, como `NNNN_descricao.sql`, com quatro dígitos e numeração contínua. São embutidas no binário.
- **Só para frente.** Não há migration de volta. Antes de aplicar qualquer migration pendente, o serviço copia o banco; reverter é voltar o binário e a cópia (spec 010).
- Uma migration por tarefa. Tarefas com migration nunca rodam em paralelo entre si.
- Uma migration publicada em uma versão nunca é editada; corrige-se com outra.
- Cada migration roda em uma transação e é registrada em `schema_migrations` (número, nome, resumo SHA-256 do conteúdo, aplicada em). Na inicialização, um resumo divergente de uma migration já aplicada impede o serviço de iniciar.
- Mudança incompatível com a versão anterior do binário só em versão maior.

## Convenções

- Nomes de tabelas e colunas em inglês, `snake_case`.
- Chave primária interna `id INTEGER PRIMARY KEY`; identificador público `public_id TEXT UNIQUE` (ULID), usado em URLs.
- Instantes em UTC, como texto ISO 8601 (`2026-12-24T15:04:05Z`).
- Endereços e redes como texto canônico (`10.255.1.7`, `192.0.2.0/24`), validados na aplicação.
- Remoção lógica onde o histórico precisa da referência: coluna `deleted_at`.
- Segredos: só resumos (senha, senha provisória, códigos de recuperação, identificador de sessão) ou conteúdo cifrado (segredo do TOTP). **Nenhuma chave privada WireGuard.**

## Esquema previsto

O esquema definitivo é o das migrations. Esta tabela orienta a primeira versão.

| Tabela | Conteúdo | Spec |
|---|---|---|
| `schema_migrations` | Controle das migrations | — |
| `settings` | Pares chave e valor de configuração editável pelo painel | 007 |
| `sites` | Nome, descrição, localidade, saída independente, estado, IP de túnel, chave pública, mascarar origem, script desatualizado, manutenção até | 003, 005 |
| `site_networks` | Site, bloco real, modo, bloco atribuído, descrição | 003, 005 |
| `equipments` | Site, nome, IP real, tipo, observação | 005 |
| `equipment_checks` | Equipamento, último resultado do teste de alcance | 008 |
| `site_groups` | Nome, descrição | 004, 005 |
| `site_group_members` | Grupo, site | 004 |
| `teams` | Nome, descrição | 006 |
| `team_site_groups` | Equipe, grupo de sites | 004 |
| `people` | Nome, e-mail, equipe, estado, validade, papel, resumo da senha, segredo TOTP cifrado, último passo TOTP aceito, senha provisória (resumo e validade), observação | 006, 007 |
| `devices` | Pessoa, nome, chave pública, IP de túnel, estado, configuração desatualizada, revogado em | 003, 006 |
| `address_quarantine` | IP liberado e até quando não pode ser reutilizado | 003 |
| `sessions` | Resumo do identificador, pessoa, criada em, último uso, IP, navegador, confirmação de senha em | 007 |
| `recovery_codes` | Pessoa, resumo do código, usado em | 007 |
| `login_attempts` | E-mail informado (resumo), IP, quando, sucesso | 007 |
| `allowed_ips` | Endereço ou bloco, descrição | 004, 007 |
| `connections` | Tipo e identificação do par, início, fim, IP de origem, bytes | 008 |
| `connection_events` | Conexão, quando, tipo, detalhe | 008 |
| `alerts` | Tipo, alvo, texto, criado em, estado de envio, tentativas, próxima tentativa | 008 |
| `audit_log` | Quando, autor, ação, alvo, antes, depois, IP | 008 |
| `backup_pulls` | Quando o backup foi buscado e por qual origem | 010 |

Índices mínimos: `connections(peer_type, peer_id, started_at)`, `connections(ended_at)`, `audit_log(at)`, `alerts(state, next_attempt_at)`, `login_attempts(ip, at)`, `sessions(person_id)`.

## Retenção

Aplicada por rotina diária (spec 008): `connections`, `connection_events`, `alerts`, `audit_log` e dispositivos revogados com mais de 12 meses; `login_attempts` com mais de 24 horas; `sessions` expiradas; `address_quarantine` vencida.

## Testes

Cada teste abre um banco novo em diretório temporário e aplica todas as migrations (spec 011). Um teste garante que aplicar as migrations do zero e aplicá-las sobre o esquema da versão anterior dão o mesmo resultado.
