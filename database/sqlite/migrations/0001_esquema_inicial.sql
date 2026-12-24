-- Esquema inicial. Convenções em database/sqlite/README.md.
--
-- Os estados enumerados usam os valores das constantes de internal/core; um
-- teste de internal/store compara as restrições CHECK com elas.
-- Nenhuma chave privada WireGuard é guardada aqui (ADR 0005).

CREATE TABLE settings (
    key   TEXT PRIMARY KEY CHECK (key <> ''),
    value TEXT NOT NULL
) STRICT;

-- Sites ----------------------------------------------------------------------

CREATE TABLE sites (
    id                INTEGER PRIMARY KEY,
    public_id         TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    name              TEXT    NOT NULL CHECK (name <> ''),
    description       TEXT    NOT NULL DEFAULT '',
    locality          TEXT    NOT NULL DEFAULT '',
    uplink            TEXT    NOT NULL DEFAULT '',
    state             TEXT    NOT NULL DEFAULT 'pending'
                              CHECK (state IN ('pending', 'active', 'disabled')),
    tunnel_addr       TEXT    NOT NULL,
    public_key        TEXT    NOT NULL UNIQUE,
    masquerade_source INTEGER NOT NULL DEFAULT 1 CHECK (masquerade_source IN (0, 1)),
    script_outdated   INTEGER NOT NULL DEFAULT 0 CHECK (script_outdated IN (0, 1)),
    maintenance_until TEXT,
    created_at        TEXT    NOT NULL,
    deleted_at        TEXT
) STRICT;

-- Site removido mantém nome e IP de túnel para o histórico (spec 005), sem
-- impedir que um site novo os use depois.
CREATE UNIQUE INDEX sites_name_active ON sites (name COLLATE NOCASE) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX sites_tunnel_addr_active ON sites (tunnel_addr) WHERE deleted_at IS NULL;

CREATE TABLE site_networks (
    id              INTEGER PRIMARY KEY,
    public_id       TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    site_id         INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    real_prefix     TEXT    NOT NULL,
    mode            TEXT    NOT NULL CHECK (mode IN ('direct', 'translated')),
    assigned_prefix TEXT    UNIQUE,
    description     TEXT    NOT NULL DEFAULT '',
    UNIQUE (site_id, real_prefix),
    -- O bloco atribuído existe se, e somente se, a rede é traduzida.
    CHECK ((mode = 'translated') = (assigned_prefix IS NOT NULL))
) STRICT;

-- Segunda barreira contra bloco efetivo repetido. A sobreposição parcial é
-- conferida na aplicação (spec 003, RF-05).
CREATE UNIQUE INDEX site_networks_direct_prefix ON site_networks (real_prefix) WHERE mode = 'direct';

CREATE TABLE equipments (
    id        INTEGER PRIMARY KEY,
    public_id TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    site_id   INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    name      TEXT    NOT NULL CHECK (name <> ''),
    addr      TEXT    NOT NULL,
    kind      TEXT    NOT NULL DEFAULT '',
    note      TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX equipments_site ON equipments (site_id);

-- Só o último resultado do teste de alcance (spec 008, RF-19).
CREATE TABLE equipment_checks (
    equipment_id INTEGER PRIMARY KEY REFERENCES equipments (id) ON DELETE CASCADE,
    checked_at   TEXT    NOT NULL,
    sent         INTEGER NOT NULL CHECK (sent >= 0),
    received     INTEGER NOT NULL CHECK (received BETWEEN 0 AND sent),
    avg_rtt_us   INTEGER CHECK (avg_rtt_us >= 0)
) STRICT;

CREATE TABLE site_groups (
    id          INTEGER PRIMARY KEY,
    public_id   TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    name        TEXT    NOT NULL COLLATE NOCASE UNIQUE CHECK (name <> ''),
    description TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE site_group_members (
    site_group_id INTEGER NOT NULL REFERENCES site_groups (id) ON DELETE CASCADE,
    site_id       INTEGER NOT NULL REFERENCES sites (id) ON DELETE CASCADE,
    PRIMARY KEY (site_group_id, site_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX site_group_members_site ON site_group_members (site_id);

-- Pessoas --------------------------------------------------------------------

CREATE TABLE teams (
    id          INTEGER PRIMARY KEY,
    public_id   TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    name        TEXT    NOT NULL COLLATE NOCASE UNIQUE CHECK (name <> ''),
    description TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE team_site_groups (
    team_id       INTEGER NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    site_group_id INTEGER NOT NULL REFERENCES site_groups (id) ON DELETE CASCADE,
    PRIMARY KEY (team_id, site_group_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX team_site_groups_group ON team_site_groups (site_group_id);

CREATE TABLE people (
    id                       INTEGER PRIMARY KEY,
    public_id                TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    name                     TEXT    CHECK (name <> ''),
    email                    TEXT    COLLATE NOCASE UNIQUE CHECK (email <> ''),
    team_id                  INTEGER REFERENCES teams (id) ON DELETE RESTRICT,
    state                    TEXT    NOT NULL DEFAULT 'active'
                                     CHECK (state IN ('active', 'suspended')),
    expires_at               TEXT,
    role                     TEXT    NOT NULL DEFAULT 'none'
                                     CHECK (role IN ('none', 'operator', 'admin')),
    note                     TEXT    NOT NULL DEFAULT '',
    -- Resumo Argon2id.
    password_hash            TEXT,
    temp_password_hash       TEXT,
    temp_password_expires_at TEXT,
    -- Cifrado com AES-256-GCM; a chave fica fora do banco (spec 007, RNF-03).
    totp_secret_encrypted    BLOB,
    totp_last_step           INTEGER,
    created_at               TEXT    NOT NULL,
    deleted_at               TEXT,
    CHECK ((temp_password_hash IS NULL) = (temp_password_expires_at IS NULL)),
    -- Pessoa existente tem nome, e-mail e equipe. Da removida fica só o
    -- identificador neutro (spec 006, RF-07), sem prender a equipe.
    CHECK (
        (deleted_at IS NULL AND name IS NOT NULL AND email IS NOT NULL AND team_id IS NOT NULL)
        OR (deleted_at IS NOT NULL AND name IS NULL AND email IS NULL AND team_id IS NULL
            AND note = '' AND password_hash IS NULL AND temp_password_hash IS NULL
            AND totp_secret_encrypted IS NULL)
    )
) STRICT;

CREATE INDEX people_team ON people (team_id);

CREATE TABLE devices (
    id              INTEGER PRIMARY KEY,
    public_id       TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    person_id       INTEGER NOT NULL REFERENCES people (id) ON DELETE RESTRICT,
    name            TEXT    NOT NULL CHECK (name <> ''),
    public_key      TEXT    NOT NULL UNIQUE,
    tunnel_addr     TEXT    NOT NULL,
    state           TEXT    NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'revoked')),
    config_outdated INTEGER NOT NULL DEFAULT 0 CHECK (config_outdated IN (0, 1)),
    created_at      TEXT    NOT NULL,
    revoked_at      TEXT,
    CHECK ((state = 'revoked') = (revoked_at IS NOT NULL))
) STRICT;

CREATE INDEX devices_person ON devices (person_id);
CREATE UNIQUE INDEX devices_tunnel_addr_active ON devices (tunnel_addr) WHERE state = 'active';

CREATE TABLE address_quarantine (
    addr        TEXT PRIMARY KEY,
    reusable_at TEXT NOT NULL
) STRICT;

-- Acesso ao painel -----------------------------------------------------------

CREATE TABLE sessions (
    id                    INTEGER PRIMARY KEY,
    public_id             TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    -- SHA-256 do valor do cookie (spec 007, RF-15).
    token_hash            BLOB    NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    person_id             INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    created_at            TEXT    NOT NULL,
    last_seen_at          TEXT    NOT NULL,
    source_ip             TEXT    NOT NULL,
    user_agent            TEXT    NOT NULL DEFAULT '',
    password_confirmed_at TEXT
) STRICT;

CREATE INDEX sessions_person ON sessions (person_id);

CREATE TABLE recovery_codes (
    id        INTEGER PRIMARY KEY,
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    code_hash TEXT    NOT NULL,
    used_at   TEXT,
    UNIQUE (person_id, code_hash)
) STRICT;

CREATE TABLE login_attempts (
    id         INTEGER PRIMARY KEY,
    -- Resumo do e-mail informado, que pode não ser de ninguém cadastrado.
    email_hash BLOB    NOT NULL,
    ip         TEXT    NOT NULL,
    at         TEXT    NOT NULL,
    success    INTEGER NOT NULL CHECK (success IN (0, 1))
) STRICT;

CREATE INDEX login_attempts_ip ON login_attempts (ip, at);
CREATE INDEX login_attempts_email ON login_attempts (email_hash, at);

CREATE TABLE allowed_ips (
    id          INTEGER PRIMARY KEY,
    public_id   TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    prefix      TEXT    NOT NULL UNIQUE,
    description TEXT    NOT NULL DEFAULT ''
) STRICT;

-- Histórico, alertas e auditoria ----------------------------------------------

-- peer_id é o public_id do site ou do dispositivo, conforme peer_type. Não há
-- chave estrangeira: a referência aponta para duas tabelas.
CREATE TABLE connections (
    id         INTEGER PRIMARY KEY,
    public_id  TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    peer_type  TEXT    NOT NULL CHECK (peer_type IN ('site', 'device')),
    peer_id    TEXT    NOT NULL CHECK (peer_id <> ''),
    started_at TEXT    NOT NULL,
    ended_at   TEXT,
    source_ip  TEXT,
    rx_bytes   INTEGER NOT NULL DEFAULT 0 CHECK (rx_bytes >= 0),
    tx_bytes   INTEGER NOT NULL DEFAULT 0 CHECK (tx_bytes >= 0)
) STRICT;

CREATE INDEX connections_peer ON connections (peer_type, peer_id, started_at);
CREATE INDEX connections_ended ON connections (ended_at);
-- Cada par tem no máximo uma conexão aberta (core.ConnectionRecorder).
CREATE UNIQUE INDEX connections_one_open ON connections (peer_type, peer_id) WHERE ended_at IS NULL;

CREATE TABLE connection_events (
    id            INTEGER PRIMARY KEY,
    connection_id INTEGER NOT NULL REFERENCES connections (id) ON DELETE CASCADE,
    at            TEXT    NOT NULL,
    kind          TEXT    NOT NULL CHECK (kind <> ''),
    detail        TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX connection_events_connection ON connection_events (connection_id, at);

CREATE TABLE alerts (
    id              INTEGER PRIMARY KEY,
    public_id       TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    kind            TEXT    NOT NULL CHECK (kind IN (
                        'site_offline', 'site_back', 'site_unstable', 'account_locked',
                        'backup_not_pulled', 'certificate_expiring', 'reconcile_failing',
                        'disk_usage')),
    target          TEXT    NOT NULL DEFAULT '',
    text            TEXT    NOT NULL CHECK (text <> ''),
    created_at      TEXT    NOT NULL,
    state           TEXT    NOT NULL DEFAULT 'pending'
                            CHECK (state IN ('pending', 'sent', 'failed')),
    attempts        INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at TEXT
) STRICT;

CREATE INDEX alerts_queue ON alerts (state, next_attempt_at);

CREATE TABLE audit_log (
    id              INTEGER PRIMARY KEY,
    public_id       TEXT    NOT NULL UNIQUE CHECK (public_id <> ''),
    at              TEXT    NOT NULL,
    actor_kind      TEXT    NOT NULL CHECK (actor_kind IN ('person', 'cli', 'system')),
    -- public_id da pessoa. Sem chave estrangeira: o registro sobrevive a ela.
    actor_person_id TEXT,
    action          TEXT    NOT NULL CHECK (action <> ''),
    target          TEXT    NOT NULL DEFAULT '',
    before          TEXT    NOT NULL DEFAULT '',
    after           TEXT    NOT NULL DEFAULT '',
    source_ip       TEXT,
    CHECK (actor_person_id IS NULL OR actor_kind = 'person')
) STRICT;

CREATE INDEX audit_log_at ON audit_log (at);

-- A auditoria só recebe acréscimos (spec 008, RF-25). A exclusão fica livre
-- para a rotina de retenção.
CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN
    SELECT RAISE(ABORT, 'audit_log só recebe acréscimos');
END;

CREATE TABLE backup_pulls (
    id        INTEGER PRIMARY KEY,
    pulled_at TEXT NOT NULL,
    source    TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX backup_pulls_at ON backup_pulls (pulled_at);
