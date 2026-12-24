package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/S1ngul4r1ty18/CxNetVPN/database/sqlite/migrations"
)

const (
	parentSQL = "CREATE TABLE parent (id INTEGER PRIMARY KEY, name TEXT) STRICT;"
	childSQL  = "CREATE TABLE child (id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES parent (id) ON DELETE CASCADE) STRICT;"
)

// reopen fecha db e abre o mesmo arquivo com outras migrations.
func reopen(t *testing.T, db *DB, source fs.FS) (*DB, error) {
	t.Helper()
	closeDB(t, db)
	reopened, err := open(t.Context(), db.path, fixedClock{}, source)
	if err == nil {
		t.Cleanup(func() { closeDB(t, reopened) })
	}
	return reopened, err
}

func versions(list []Migration) []int {
	out := []int{}
	for _, m := range list {
		out = append(out, m.Version)
	}
	return out
}

func TestMigrateNewDatabaseRecordsChecksum(t *testing.T) {
	db := newMigratedDB(t)

	content, err := fs.ReadFile(migrations.FS, "0001_esquema_inicial.sql")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)

	var name, checksum, appliedAt string
	err = db.read.QueryRowContext(t.Context(),
		"SELECT name, checksum, applied_at FROM schema_migrations WHERE version = ?", 1).Scan(&name, &checksum, &appliedAt)
	if err != nil {
		t.Fatal(err)
	}
	if name != "esquema_inicial" {
		t.Errorf("name = %q", name)
	}
	if want := hex.EncodeToString(sum[:]); checksum != want {
		t.Errorf("checksum = %s, esperado %s", checksum, want)
	}
	if want := "2026-01-02T03:04:05Z"; appliedAt != want {
		t.Errorf("applied_at = %s, esperado %s", appliedAt, want)
	}
}

func TestMigrateTwiceDoesNothing(t *testing.T) {
	db := newMigratedDB(t)
	before := schema(t, db)
	if applied := migrate(t, db); len(applied) != 0 {
		t.Errorf("a segunda execução aplicou %v", applied)
	}
	if !slices.Equal(schema(t, db), before) {
		t.Error("a segunda execução mudou o esquema")
	}
}

func TestMigrateAppliesOnlyPendingInOrder(t *testing.T) {
	source := files(map[string]string{"0001_parent.sql": parentSQL})
	db := newDB(t, source)
	if got := versions(migrate(t, db)); !slices.Equal(got, []int{1}) {
		t.Fatalf("aplicadas = %v", got)
	}

	source["0002_child.sql"] = files(map[string]string{"x": childSQL})["x"]
	source["0003_index.sql"] = files(map[string]string{"x": "CREATE INDEX child_parent ON child (parent_id);"})["x"]
	db, err := reopen(t, db, source)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := db.Pending(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := versions(pending); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("pendentes = %v", got)
	}
	if got := versions(migrate(t, db)); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("aplicadas = %v", got)
	}
}

func TestOpenRefusesChangedMigration(t *testing.T) {
	db := newDB(t, files(map[string]string{"0001_parent.sql": parentSQL}))
	migrate(t, db)

	_, err := reopen(t, db, files(map[string]string{"0001_parent.sql": parentSQL + " -- editada"}))
	if !errors.Is(err, ErrMigrationChanged) {
		t.Fatalf("err = %v, esperado ErrMigrationChanged", err)
	}
	if !strings.Contains(err.Error(), "0001_parent") {
		t.Errorf("a mensagem não diz qual migration mudou: %v", err)
	}
}

func TestOpenRefusesDatabaseNewerThanProgram(t *testing.T) {
	source := files(map[string]string{"0001_parent.sql": parentSQL, "0002_child.sql": childSQL})
	db := newDB(t, source)
	migrate(t, db)

	delete(source, "0002_child.sql")
	if _, err := reopen(t, db, source); !errors.Is(err, ErrDatabaseNewer) {
		t.Errorf("err = %v, esperado ErrDatabaseNewer", err)
	}
}

func TestOpenRefusesGapInHistory(t *testing.T) {
	source := files(map[string]string{"0001_parent.sql": parentSQL, "0002_child.sql": childSQL})
	db := newDB(t, source)
	migrate(t, db)
	if _, err := db.write.ExecContext(t.Context(), "DELETE FROM schema_migrations WHERE version = ?", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := reopen(t, db, source); !errors.Is(err, ErrMigrationGap) {
		t.Errorf("err = %v, esperado ErrMigrationGap", err)
	}
}

func TestLoadMigrationsRefusesBadNumbering(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		gap   bool
	}{
		"lacuna":              {[]string{"0001_a.sql", "0003_c.sql"}, true},
		"não começa em 0001":  {[]string{"0002_b.sql"}, true},
		"número repetido":     {[]string{"0001_a.sql", "0001_b.sql"}, true},
		"número curto":        {[]string{"1_a.sql"}, false},
		"sem descrição":       {[]string{"0001.sql"}, false},
		"maiúsculas no nome":  {[]string{"0001_Inicial.sql"}, false},
		"arquivo sem número":  {[]string{"0001_a.sql", "rascunho.sql"}, false},
		"espaço na descrição": {[]string{"0001_a b.sql"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			contents := map[string]string{}
			for _, f := range c.files {
				contents[f] = ""
			}
			path := filepath.Join(t.TempDir(), "test.db")
			_, err := create(t.Context(), path, fixedClock{}, files(contents))
			if err == nil {
				t.Fatal("numeração inválida foi aceita")
			}
			if errors.Is(err, ErrMigrationGap) != c.gap {
				t.Errorf("err = %v; lacuna esperada: %v", err, c.gap)
			}
		})
	}
}

func TestFailedMigrationIsFullyUndone(t *testing.T) {
	db := newDB(t, files(map[string]string{
		"0001_parent.sql": parentSQL,
		"0002_broken.sql": "CREATE TABLE half (id INTEGER PRIMARY KEY) STRICT; INSERT INTO missing VALUES (1);",
		"0003_child.sql":  childSQL,
	}))
	applied, err := db.Migrate(t.Context())
	if err == nil || !strings.Contains(err.Error(), "0002_broken") {
		t.Fatalf("err = %v, esperada falha citando 0002_broken", err)
	}
	if got := versions(applied); !slices.Equal(got, []int{1}) {
		t.Errorf("aplicadas = %v, esperado só a 1", got)
	}
	if got := queryString(t, db.read, "SELECT count(*) FROM sqlite_master WHERE name IN ('half', 'child')"); got != "0" {
		t.Error("sobrou tabela da migration que falhou ou de uma seguinte")
	}
	pending, err := db.Pending(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := versions(pending); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("pendentes = %v", got)
	}
}

// Recriar uma tabela é a única forma de mudar uma restrição no SQLite. Com as
// chaves estrangeiras ligadas, o DROP TABLE apagaria as filhas em cascata.
func TestMigrationCanRebuildReferencedTable(t *testing.T) {
	db := newDB(t, files(map[string]string{
		"0001_parent.sql": parentSQL + childSQL + "INSERT INTO parent VALUES (1, 'a'); INSERT INTO child VALUES (1, 1);",
		"0002_rebuild.sql": `CREATE TABLE parent_new (id INTEGER PRIMARY KEY, name TEXT NOT NULL) STRICT;
			INSERT INTO parent_new SELECT id, name FROM parent;
			DROP TABLE parent;
			ALTER TABLE parent_new RENAME TO parent;`,
	}))
	migrate(t, db)
	if got := queryString(t, db.read, "SELECT count(*) FROM child"); got != "1" {
		t.Errorf("linhas filhas = %s, esperado 1", got)
	}
}

func TestMigrationLeavingOrphansIsRefused(t *testing.T) {
	db := newDB(t, files(map[string]string{
		"0001_parent.sql": parentSQL + childSQL + "INSERT INTO parent VALUES (1, 'a'); INSERT INTO child VALUES (1, 1);",
		"0002_orphan.sql": "DELETE FROM parent;",
	}))
	_, err := db.Migrate(t.Context())
	if err == nil || !strings.Contains(err.Error(), "child para parent") {
		t.Fatalf("err = %v, esperada recusa citando child para parent", err)
	}
	if got := queryString(t, db.read, "SELECT count(*) FROM parent"); got != "1" {
		t.Error("a migration recusada não foi desfeita")
	}
}

func TestConcurrentMigrateAppliesOnce(t *testing.T) {
	first := newDB(t, migrations.FS)
	second, err := Open(t.Context(), first.path, fixedClock{})
	if err != nil {
		t.Fatal(err)
	}
	defer closeDB(t, second)

	var wg sync.WaitGroup
	counts := make([]int, 2)
	errs := make([]error, 2)
	for i, db := range []*DB{first, second} {
		wg.Go(func() {
			applied, err := db.Migrate(t.Context())
			counts[i], errs[i] = len(applied), err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("Migrate concorrente: %v", err)
	}
	if got, want := counts[0]+counts[1], len(first.migrations); got != want {
		t.Errorf("aplicações = %d, esperado %d", got, want)
	}
}

// schema devolve o SQL de tudo o que existe no banco.
func schema(t *testing.T, db *DB) []string {
	t.Helper()
	rows, err := db.read.QueryContext(t.Context(),
		"SELECT type || ' ' || name || ': ' || coalesce(sql, '') FROM sqlite_master ORDER BY type, name")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Um banco que passou por cada versão termina igual a um criado do zero.
func TestUpgradeFromEachVersionMatchesFreshSchema(t *testing.T) {
	fresh := newMigratedDB(t)
	want := schema(t, fresh)

	source := map[string]string{}
	db := newDB(t, files(source))
	for _, m := range fresh.migrations {
		source[m.String()+".sql"] = m.sql
		next, err := reopen(t, db, files(source))
		if err != nil {
			t.Fatal(err)
		}
		db = next
		migrate(t, db)
	}
	if got := schema(t, db); !slices.Equal(got, want) {
		t.Errorf("esquema em etapas:\n%s\n\ndo zero:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
