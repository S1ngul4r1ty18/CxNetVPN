package store

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/S1ngul4r1ty18/CxNetVPN/database/sqlite/migrations"
)

var testNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type fixedClock struct{}

// Now devolve o instante em outro fuso, para provar que o banco grava em UTC.
func (fixedClock) Now() time.Time { return testNow.In(time.FixedZone("teste", -3*60*60)) }

func closeDB(t *testing.T, db *DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Errorf("fechar o banco: %v", err)
	}
}

// newDB cria um banco vazio com as migrations de source, sem aplicá-las.
func newDB(t *testing.T, source fs.FS) *DB {
	t.Helper()
	db, err := create(t.Context(), filepath.Join(t.TempDir(), "test.db"), fixedClock{}, source)
	if err != nil {
		t.Fatalf("criar o banco: %v", err)
	}
	t.Cleanup(func() { closeDB(t, db) })
	return db
}

func migrate(t *testing.T, db *DB) []Migration {
	t.Helper()
	applied, err := db.Migrate(t.Context())
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return applied
}

// newMigratedDB cria um banco com o esquema real.
func newMigratedDB(t *testing.T) *DB {
	t.Helper()
	db := newDB(t, migrations.FS)
	migrate(t, db)
	return db
}

func queryString(t *testing.T, pool *sql.DB, query string, args ...any) string {
	t.Helper()
	var s string
	if err := pool.QueryRowContext(t.Context(), query, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return s
}

func files(contents map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, content := range contents {
		m[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return m
}

func TestOpenAppliesParameters(t *testing.T) {
	db := newDB(t, migrations.FS)

	for _, c := range []struct {
		name string
		pool *sql.DB
		want map[string]string
	}{
		{"escrita", db.write, map[string]string{
			"journal_mode": "wal", "foreign_keys": "1", "busy_timeout": "5000", "synchronous": "1", "query_only": "0",
		}},
		{"leitura", db.read, map[string]string{
			"journal_mode": "wal", "foreign_keys": "1", "busy_timeout": "5000", "synchronous": "1", "query_only": "1",
		}},
	} {
		for pragma, want := range c.want {
			if got := queryString(t, c.pool, "PRAGMA "+pragma); got != want {
				t.Errorf("%s: %s = %s, esperado %s", c.name, pragma, got, want)
			}
		}
	}
	if got := db.write.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("conexões de escrita = %d, esperado 1", got)
	}
}

func TestReadPoolRefusesWrites(t *testing.T) {
	db := newMigratedDB(t)
	if _, err := db.read.ExecContext(t.Context(), "INSERT INTO settings (key, value) VALUES (?, ?)", "a", "b"); err == nil {
		t.Error("a conexão de leitura aceitou uma escrita")
	}
}

func TestOpenMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	if _, err := Open(t.Context(), path, fixedClock{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open sem arquivo: err = %v, esperado fs.ErrNotExist", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open criou o arquivo (err = %v)", err)
	}
}

func TestOpenAndCreateRefuseInvalidPath(t *testing.T) {
	if _, err := Open(t.Context(), "", fixedClock{}); err == nil {
		t.Error("Open aceitou caminho vazio")
	}
	if _, err := Create(t.Context(), "", fixedClock{}); err == nil {
		t.Error("Create aceitou caminho vazio")
	}
	if _, err := Create(t.Context(), filepath.Join(t.TempDir(), "sem", "pasta.db"), fixedClock{}); err == nil {
		t.Error("Create aceitou pasta inexistente")
	}
}

func TestOpenRefusesFileThatIsNotADatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "texto.db")
	if err := os.WriteFile(path, []byte(strings.Repeat("isto não é um banco\n", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), path, fixedClock{}); err == nil {
		t.Error("Open aceitou um arquivo que não é banco")
	}
}

func TestCreateRestrictsPermissionsAndKeepsPathLiteral(t *testing.T) {
	dir := t.TempDir()
	// Sem escape, o "?" cortaria o nome e abriria outro arquivo.
	path := filepath.Join(dir, "banco 100%?mode=memory.db")
	db, err := Create(t.Context(), path, fixedClock{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer closeDB(t, db)
	migrate(t, db)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("nenhum arquivo criado")
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), filepath.Base(path)) {
			t.Errorf("arquivo inesperado: %q", entry.Name())
		}
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%q com permissão %v, esperado 0600", entry.Name(), info.Mode().Perm())
		}
	}
}

func TestBackupIsIntactCopy(t *testing.T) {
	db := newMigratedDB(t)
	if _, err := db.write.ExecContext(t.Context(),
		"INSERT INTO settings (key, value) VALUES (?, ?)", "exemplo", "valor"); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copia.db")
	if err := db.Backup(t.Context(), dst); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("cópia com permissão %v, esperado 0600", info.Mode().Perm())
	}

	backup, err := Open(t.Context(), dst, fixedClock{})
	if err != nil {
		t.Fatalf("abrir a cópia: %v", err)
	}
	defer closeDB(t, backup)
	if got := queryString(t, backup.read, "PRAGMA integrity_check"); got != "ok" {
		t.Errorf("integrity_check = %s", got)
	}
	if got := queryString(t, backup.read, "SELECT value FROM settings WHERE key = ?", "exemplo"); got != "valor" {
		t.Errorf("valor na cópia = %q", got)
	}
}

func TestBackupRefusesExistingFile(t *testing.T) {
	db := newMigratedDB(t)
	dst := filepath.Join(t.TempDir(), "existente")
	if err := os.WriteFile(dst, []byte("conteúdo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(t.Context(), dst); !errors.Is(err, fs.ErrExist) {
		t.Errorf("err = %v, esperado fs.ErrExist", err)
	}
	content, err := os.ReadFile(dst) // #nosec G304 -- caminho do próprio teste
	if err != nil || string(content) != "conteúdo" {
		t.Errorf("o arquivo existente foi alterado: %q, %v", content, err)
	}
}

func TestBackupFailureLeavesNoFile(t *testing.T) {
	db := newDB(t, migrations.FS)
	dst := filepath.Join(t.TempDir(), "copia.db")
	if err := db.write.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(t.Context(), dst); err == nil {
		t.Fatal("Backup com o banco fechado não falhou")
	}
	if _, err := os.Stat(dst); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a cópia incompleta ficou para trás (err = %v)", err)
	}
}
