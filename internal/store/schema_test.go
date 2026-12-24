package store

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const at = "2026-01-02T03:04:05Z"

func exec(t *testing.T, db *DB, query string, args ...any) {
	t.Helper()
	if _, err := db.write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// mustFail exige que o comando viole uma restrição do tipo dado ("CHECK",
// "FOREIGN KEY", "UNIQUE").
func mustFail(t *testing.T, db *DB, constraint, query string, args ...any) {
	t.Helper()
	_, err := db.write.ExecContext(t.Context(), query, args...)
	if err == nil {
		t.Errorf("aceito, esperada violação de %s: %s %v", constraint, query, args)
		return
	}
	if !strings.Contains(err.Error(), constraint+" constraint failed") {
		t.Errorf("err = %v, esperada violação de %s: %s", err, constraint, query)
	}
}

const (
	insertSite   = "INSERT INTO sites (public_id, name, tunnel_addr, public_key, created_at) VALUES (?, ?, ?, ?, '" + at + "')"
	insertTeam   = "INSERT INTO teams (id, public_id, name) VALUES (?, ?, ?)"
	insertPerson = "INSERT INTO people (public_id, name, email, team_id, created_at) VALUES (?, ?, ?, ?, '" + at + "')"
	insertDevice = "INSERT INTO devices (public_id, person_id, name, public_key, tunnel_addr, created_at) VALUES (?, 1, 'notebook', ?, ?, '" + at + "')"
)

// seed grava um site, uma equipe, uma pessoa e um dispositivo, todos de
// identificador interno 1.
func seed(t *testing.T) *DB {
	t.Helper()
	db := newMigratedDB(t)
	exec(t, db, insertSite, "site-1", "Site Exemplo", "10.255.1.1", "chave-site-1")
	exec(t, db, insertTeam, 1, "team-1", "Equipe Exemplo")
	exec(t, db, insertPerson, "person-1", "Pessoa Exemplo", "pessoa@example.test", 1)
	exec(t, db, insertDevice, "device-1", "chave-device-1", "10.255.10.1")
	return db
}

// coreEnums lê os valores das constantes tipadas de texto de internal/core,
// por tipo. Ler o código-fonte faz o teste acusar uma constante nova.
func coreEnums(t *testing.T) map[string][]string {
	t.Helper()
	paths, err := filepath.Glob("../core/*.go")
	if err != nil || len(paths) == 0 {
		t.Fatalf("arquivos de internal/core: %v, %v", paths, err)
	}
	enums := map[string][]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				value := spec.(*ast.ValueSpec)
				typeName, ok := value.Type.(*ast.Ident)
				if !ok {
					continue
				}
				for _, expr := range value.Values {
					lit, ok := expr.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					text, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					enums[typeName.Name] = append(enums[typeName.Name], text)
				}
			}
		}
	}
	return enums
}

func TestEnumChecksMatchCore(t *testing.T) {
	db := newMigratedDB(t)
	enums := coreEnums(t)
	quoted := regexp.MustCompile(`'([^']*)'`)

	columns := []struct{ table, column, coreType string }{
		{"sites", "state", "SiteState"},
		{"site_networks", "mode", "NetworkMode"},
		{"people", "state", "PersonState"},
		{"people", "role", "Role"},
		{"devices", "state", "DeviceState"},
		{"connections", "peer_type", "PeerKind"},
		{"alerts", "kind", "AlertKind"},
		{"alerts", "state", "AlertState"},
		{"audit_log", "actor_kind", "ActorKind"},
	}
	covered := map[string]bool{}
	for _, c := range columns {
		covered[c.coreType] = true
		ddl := queryString(t, db.read, "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?", c.table)
		check := regexp.MustCompile(`CHECK \(` + c.column + ` IN \(([^)]*)\)`).FindStringSubmatch(ddl)
		if check == nil {
			t.Errorf("%s.%s não tem CHECK com a lista de valores", c.table, c.column)
			continue
		}
		var got []string
		for _, m := range quoted.FindAllStringSubmatch(check[1], -1) {
			got = append(got, m[1])
		}
		want := slices.Clone(enums[c.coreType])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s.%s aceita %v; core.%s tem %v", c.table, c.column, got, c.coreType, want)
		}
	}
	for name := range enums {
		if !covered[name] {
			t.Errorf("core.%s é enumerado e não está associado a nenhuma coluna neste teste", name)
		}
	}
}

func TestUnknownStateViolatesCheck(t *testing.T) {
	db := seed(t)
	mustFail(t, db, "CHECK", "UPDATE sites SET state = ?", "ativo")
	mustFail(t, db, "CHECK", "UPDATE people SET state = ?", "expired")
	mustFail(t, db, "CHECK", "UPDATE people SET role = ?", "root")
	mustFail(t, db, "CHECK", "UPDATE devices SET state = ?", "")
	mustFail(t, db, "CHECK", "INSERT INTO site_networks (public_id, site_id, real_prefix, mode) VALUES ('n', 1, '192.0.2.0/24', ?)", "direto")
	mustFail(t, db, "CHECK", "INSERT INTO connections (public_id, peer_type, peer_id, started_at) VALUES ('c', ?, 'x', ?)", "hub", at)
	mustFail(t, db, "CHECK", "INSERT INTO alerts (public_id, kind, text, created_at) VALUES ('a', ?, 'x', ?)", "outro", at)
	mustFail(t, db, "CHECK", "INSERT INTO alerts (public_id, kind, text, created_at, state) VALUES ('a', 'disk_usage', 'x', ?, ?)", at, "enviado")
	mustFail(t, db, "CHECK", "INSERT INTO audit_log (public_id, at, actor_kind, action) VALUES ('l', ?, ?, 'x')", at, "robot")
}

func TestTeamDeletion(t *testing.T) {
	db := seed(t)
	mustFail(t, db, "FOREIGN KEY", "DELETE FROM teams WHERE id = ?", 1)

	// Pessoa removida não prende a equipe.
	exec(t, db, "UPDATE people SET name = NULL, email = NULL, team_id = NULL, deleted_at = ? WHERE id = 1", at)
	exec(t, db, "DELETE FROM teams WHERE id = ?", 1)
}

func TestPersonRemovalErasesPersonalData(t *testing.T) {
	db := seed(t)
	mustFail(t, db, "CHECK", "UPDATE people SET deleted_at = ?", at)
	mustFail(t, db, "CHECK", "UPDATE people SET name = NULL")
	mustFail(t, db, "CHECK", "UPDATE people SET team_id = NULL")
	mustFail(t, db, "CHECK", "UPDATE people SET temp_password_hash = 'resumo'")
}

func TestUniqueness(t *testing.T) {
	db := seed(t)
	mustFail(t, db, "UNIQUE", insertSite, "site-2", "site exemplo", "10.255.1.2", "chave-site-2")
	mustFail(t, db, "UNIQUE", insertSite, "site-2", "Outro", "10.255.1.1", "chave-site-2")
	mustFail(t, db, "UNIQUE", insertSite, "site-2", "Outro", "10.255.1.2", "chave-site-1")
	mustFail(t, db, "UNIQUE", insertPerson, "person-2", "Outra", "PESSOA@example.test", 1)
	mustFail(t, db, "UNIQUE", insertDevice, "device-2", "chave-device-2", "10.255.10.1")

	// Site removido e dispositivo revogado liberam nome e IP de túnel.
	exec(t, db, "UPDATE sites SET deleted_at = ?", at)
	exec(t, db, insertSite, "site-2", "Site Exemplo", "10.255.1.1", "chave-site-2")
	mustFail(t, db, "CHECK", "UPDATE devices SET state = 'revoked'")
	exec(t, db, "UPDATE devices SET state = 'revoked', revoked_at = ?", at)
	exec(t, db, insertDevice, "device-2", "chave-device-2", "10.255.10.1")
}

func TestSiteNetworkBlocks(t *testing.T) {
	db := seed(t)
	exec(t, db, insertSite, "site-2", "Outro Site", "10.255.1.2", "chave-site-2")
	const insert = "INSERT INTO site_networks (public_id, site_id, real_prefix, mode, assigned_prefix) VALUES (?, ?, ?, ?, ?)"

	mustFail(t, db, "CHECK", insert, "n", 1, "192.0.2.0/24", "translated", nil)
	mustFail(t, db, "CHECK", insert, "n", 1, "192.0.2.0/24", "direct", "10.254.1.0/24")

	exec(t, db, insert, "n1", 1, "192.0.2.0/24", "direct", nil)
	mustFail(t, db, "UNIQUE", insert, "n2", 2, "192.0.2.0/24", "direct", nil)
	exec(t, db, insert, "n2", 2, "192.0.2.0/24", "translated", "10.254.1.0/24")
	mustFail(t, db, "UNIQUE", insert, "n3", 2, "198.51.100.0/24", "translated", "10.254.1.0/24")
	mustFail(t, db, "FOREIGN KEY", insert, "n4", 99, "203.0.113.0/24", "direct", nil)
}

func TestOneOpenConnectionPerPeer(t *testing.T) {
	db := seed(t)
	const insert = "INSERT INTO connections (public_id, peer_type, peer_id, started_at) VALUES (?, ?, 'x', ?)"
	exec(t, db, insert, "c1", "site", at)
	mustFail(t, db, "UNIQUE", insert, "c2", "site", at)
	exec(t, db, insert, "c3", "device", at)
	exec(t, db, "UPDATE connections SET ended_at = ? WHERE public_id = 'c1'", at)
	exec(t, db, insert, "c4", "site", at)
}

func TestAuditLogRefusesUpdate(t *testing.T) {
	db := newMigratedDB(t)
	const insert = "INSERT INTO audit_log (public_id, at, actor_kind, actor_person_id, action) VALUES (?, ?, ?, ?, 'exemplo')"
	exec(t, db, insert, "l1", at, "cli", nil)
	mustFail(t, db, "CHECK", insert, "l2", at, "system", "person-1")

	if _, err := db.write.ExecContext(t.Context(), "UPDATE audit_log SET action = 'outra'"); err == nil {
		t.Error("um registro de auditoria foi alterado")
	}
	// A retenção precisa apagar.
	exec(t, db, "DELETE FROM audit_log WHERE at <= ?", at)
}

func TestNoPrivateColumnAndAllTablesStrict(t *testing.T) {
	db := newMigratedDB(t)
	rows, err := db.read.QueryContext(t.Context(), `
		SELECT t.name, t.strict, c.name
		FROM pragma_table_list AS t JOIN pragma_table_info(t.name) AS c
		WHERE t.schema = 'main' AND t.type = 'table' AND t.name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()

	tables := map[string]bool{}
	for rows.Next() {
		var table, column string
		var strict bool
		if err := rows.Scan(&table, &strict, &column); err != nil {
			t.Fatal(err)
		}
		tables[table] = true
		if !strict {
			t.Errorf("a tabela %s não é STRICT", table)
		}
		if strings.Contains(strings.ToLower(column), "private") {
			t.Errorf("coluna proibida (ADR 0005): %s.%s", table, column)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"schema_migrations", "settings", "sites", "site_networks", "equipments", "equipment_checks",
		"site_groups", "site_group_members", "teams", "team_site_groups", "people", "devices",
		"address_quarantine", "sessions", "recovery_codes", "login_attempts", "allowed_ips",
		"connections", "connection_events", "alerts", "audit_log", "backup_pulls",
	}
	for _, name := range want {
		if !tables[name] {
			t.Errorf("falta a tabela %s", name)
		}
	}
	if len(tables) != len(want) {
		t.Errorf("%d tabelas, esperadas %d: %v", len(tables), len(want), tables)
	}
}
