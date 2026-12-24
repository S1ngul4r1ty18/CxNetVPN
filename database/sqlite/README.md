# Banco de dados — SQLite

Dono: implementador-painel. Fonte da verdade do comportamento: as specs em `../../specs/`. Este arquivo descreve o esquema e as regras de migration.

## Arquivo e modo

- Produção: `/var/lib/cxnetvpn/cxnetvpn.db`. Desenvolvimento: `./tmp/cxnetvpn.db`.
- `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
- Uma conexão de escrita; leituras concorrentes, por conexões que recusam escrita (`query_only`). A CLI usa o mesmo arquivo.
- O arquivo é criado com permissão `0600`, e as cópias também.
- Todo SQL fica em `internal/store`. Toda consulta usa parâmetros. Nenhum SQL é montado por concatenação com entrada de usuário.

## Migrations

- Ficam em `./migrations/`, como `NNNN_descricao.sql`, com quatro dígitos e numeração contínua. São embutidas no binário (`migrations/migrations.go`). Nome fora do padrão, número repetido ou lacuna impedem a abertura do banco.
- **Só para frente.** Não há migration de volta. Antes de aplicar qualquer migration pendente, o serviço copia o banco; reverter é voltar o binário e a cópia (spec 010).
- Uma migration por tarefa. Tarefas com migration nunca rodam em paralelo entre si.
- Uma migration publicada em uma versão nunca é editada; corrige-se com outra.
- Cada migration roda em uma transação e é registrada em `schema_migrations` (número, nome, resumo SHA-256 do conteúdo, aplicada em). Na inicialização, um resumo divergente de uma migration já aplicada impede o serviço de iniciar, assim como um banco com migrations que o binário não conhece.
- `store.Open` só confere o histórico; não aplica nada. A ordem de quem chama é: `Pending`, `Backup` (se houver pendente), `Migrate`.
- As migrations rodam com as chaves estrangeiras desligadas, para que recriar uma tabela (única forma de mudar uma restrição no SQLite) não apague em cascata as linhas que apontam para ela. Antes de confirmar cada uma, o executor confere todas as chaves (`foreign_key_check`). Por isso uma migration que apaga linhas precisa apagar também as dependentes. O arquivo não contém `BEGIN` nem `COMMIT` de transação.
- Mudança incompatível com a versão anterior do binário só em versão maior.

## Convenções

- Nomes de tabelas e colunas em inglês, `snake_case`.
- Tabelas `STRICT`: o SQLite recusa valor de tipo errado.
- Chave primária interna `id INTEGER PRIMARY KEY`, que não sai de `internal/store`; identificador público `public_id TEXT UNIQUE` (ULID), usado em URLs e nos tipos de `internal/core`.
- Têm `public_id` todas as tabelas com tipo de identificador em `internal/core/ids.go`: `sites`, `site_networks`, `equipments`, `site_groups`, `teams`, `people`, `devices`, `allowed_ips`, `sessions`, `connections`, `alerts` e `audit_log`.
- **Valores enumerados em inglês**, iguais aos das constantes de `internal/core` (`pending`, `active`, `translated`, `revoked` e os demais), com restrição `CHECK`. Os termos em português das specs são rótulo de tela. Um teste compara as `CHECK` com as constantes: valor novo em `core` exige migration.
- Instantes em UTC, como texto ISO 8601 (`2026-12-24T15:04:05Z`).
- Endereços e redes como texto canônico (`10.255.1.7`, `192.0.2.0/24`), validados na aplicação. Em `allowed_ips`, um endereço isolado é gravado como bloco (`192.0.2.7/32`), como em `core.AllowedIP`.
- Remoção lógica onde o histórico precisa da referência: coluna `deleted_at`, em `sites` e `people`.
  - Site removido: nome e IP de túnel ficam na linha e podem ser usados por outro site. Quem remove apaga as linhas de `site_networks`, `equipments` e `site_group_members`; enquanto existirem, os blocos seguem ocupados.
  - Pessoa removida: a linha guarda só o identificador neutro. O banco exige que nome, e-mail, equipe, observação e credenciais estejam vazios.
- Referência do histórico a algo que pode ser apagado depois (`connections.peer_id`, `audit_log.actor_person_id`, `alerts.target`, `audit_log.target`) é o `public_id`, sem chave estrangeira.
- Segredos: só resumos (senha, senha provisória, códigos de recuperação, identificador de sessão) ou conteúdo cifrado (segredo do TOTP). **Nenhuma chave privada WireGuard.**

## Esquema

O esquema definitivo é o das migrations; esta tabela é o resumo.

| Tabela | Conteúdo | Spec |
|---|---|---|
| `schema_migrations` | Controle das migrations | — |
| `settings` | Pares chave e valor de configuração editável pelo painel | 007 |
| `sites` | Nome, descrição, localidade, saída independente, estado, IP de túnel, chave pública, mascarar origem, script desatualizado, manutenção até, criado em, removido em | 003, 005 |
| `site_networks` | Site, bloco real, modo, bloco atribuído, descrição | 003, 005 |
| `equipments` | Site, nome, IP real, tipo, observação | 005 |
| `equipment_checks` | Equipamento, último resultado do teste de alcance (ecos enviados e recebidos, tempo médio em microssegundos) | 008 |
| `site_groups` | Nome, descrição | 004, 005 |
| `site_group_members` | Grupo, site | 004 |
| `teams` | Nome, descrição | 006 |
| `team_site_groups` | Equipe, grupo de sites | 004 |
| `people` | Nome, e-mail, equipe, estado, validade, papel, resumo da senha, segredo TOTP cifrado, último passo TOTP aceito, senha provisória (resumo e validade), observação, criada em, removida em | 006, 007 |
| `devices` | Pessoa, nome, chave pública, IP de túnel, estado, configuração desatualizada, criado em, revogado em | 003, 006 |
| `address_quarantine` | IP liberado e até quando não pode ser reutilizado | 003 |
| `sessions` | Resumo do identificador, pessoa, criada em, último uso, IP, navegador, confirmação de senha em | 007 |
| `recovery_codes` | Pessoa, resumo do código, usado em | 007 |
| `login_attempts` | E-mail informado (resumo), IP, quando, sucesso | 007 |
| `allowed_ips` | Endereço ou bloco, descrição | 004, 007 |
| `connections` | Tipo e identificação do par, início, fim, IP de origem, bytes | 008 |
| `connection_events` | Conexão, quando, tipo, detalhe | 008 |
| `alerts` | Tipo, alvo, texto, criado em, estado de envio, tentativas, próxima tentativa | 008 |
| `audit_log` | Quando, autor (tipo e pessoa), ação, alvo, antes, depois, IP; um gatilho recusa alteração | 008 |
| `backup_pulls` | Quando o backup foi buscado e por qual origem | 010 |

Índices de consulta: `connections(peer_type, peer_id, started_at)`, `connections(ended_at)`, `audit_log(at)`, `alerts(state, next_attempt_at)`, `login_attempts(ip, at)`, `login_attempts(email_hash, at)`, `sessions(person_id)`, `backup_pulls(pulled_at)` e os das chaves estrangeiras.

Unicidade garantida pelo banco:

- nome de site (entre os não removidos), de grupo e de equipe, sem diferenciar maiúsculas ASCII; e-mail de pessoa, idem;
- chave pública, em `sites` e em `devices`; IP de túnel entre sites não removidos e entre dispositivos ativos;
- bloco real entre redes `direct`; bloco atribuído entre redes `translated`. A sobreposição parcial de blocos é conferida na aplicação;
- uma conexão aberta por par.

## Retenção

Aplicada por rotina diária (spec 008): `connections`, `connection_events`, `alerts`, `audit_log` e dispositivos revogados com mais de 12 meses; `login_attempts` com mais de 24 horas; `sessions` expiradas; `address_quarantine` vencida.

## Testes

Cada teste abre um banco novo em diretório temporário e aplica todas as migrations (spec 011): `storetest.New(t)`, em `internal/store/storetest`. Um teste garante que aplicar as migrations do zero e aplicá-las sobre o esquema da versão anterior dão o mesmo resultado.
