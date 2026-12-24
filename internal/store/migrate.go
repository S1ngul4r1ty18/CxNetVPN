package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Migration é um arquivo NNNN_descricao.sql embutido no programa.
type Migration struct {
	Version int
	// Name é a descrição do nome do arquivo.
	Name string
	// checksum é o SHA-256 do conteúdo, em hexadecimal.
	checksum string
	sql      string
}

func (m Migration) String() string {
	return fmt.Sprintf("%04d_%s", m.Version, m.Name)
}

var (
	// ErrMigrationChanged: uma migration já aplicada tem outro conteúdo no
	// programa.
	ErrMigrationChanged = errors.New("migration já aplicada foi alterada")
	// ErrMigrationGap: falta um número na sequência de migrations.
	ErrMigrationGap = errors.New("lacuna na numeração das migrations")
	// ErrDatabaseNewer: o banco tem migrations que este programa não conhece.
	ErrDatabaseNewer = errors.New("banco criado por uma versão mais nova do programa")
)

const createHistorySQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    checksum   TEXT NOT NULL,
    applied_at TEXT NOT NULL
) STRICT`

var migrationFile = regexp.MustCompile(`^([0-9]{4})_([a-z0-9_]+)\.sql$`)

// loadMigrations lê os arquivos .sql de source e exige numeração contínua a
// partir de 0001.
func loadMigrations(source fs.FS) ([]Migration, error) {
	files, err := fs.Glob(source, "*.sql")
	if err != nil {
		return nil, fmt.Errorf("listar migrations: %w", err)
	}
	slices.Sort(files)

	list := make([]Migration, 0, len(files))
	for _, file := range files {
		parts := migrationFile.FindStringSubmatch(file)
		if parts == nil {
			return nil, fmt.Errorf("nome de migration inválido: %q (esperado NNNN_descricao.sql)", file)
		}
		version, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("número da migration %q: %w", file, err)
		}
		if want := len(list) + 1; version != want {
			return nil, fmt.Errorf("%w: esperada a %04d, encontrada %s", ErrMigrationGap, want, file)
		}
		content, err := fs.ReadFile(source, file)
		if err != nil {
			return nil, fmt.Errorf("ler a migration %s: %w", file, err)
		}
		sum := sha256.Sum256(content)
		list = append(list, Migration{
			Version:  version,
			Name:     parts[2],
			checksum: hex.EncodeToString(sum[:]),
			sql:      string(content),
		})
	}
	return list, nil
}

// querier é o que *sql.DB e *sql.Tx têm em comum para consultar.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Pending devolve as migrations que faltam aplicar, em ordem, depois de
// conferir que as já aplicadas são as mesmas do programa.
func (db *DB) Pending(ctx context.Context) ([]Migration, error) {
	return pending(ctx, db.read, db.migrations)
}

func pending(ctx context.Context, q querier, known []Migration) (_ []Migration, err error) {
	var tables int
	err = q.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'").Scan(&tables)
	if err != nil {
		return nil, fmt.Errorf("ler o histórico de migrations: %w", err)
	}
	if tables == 0 {
		return known, nil
	}

	rows, err := q.QueryContext(ctx, "SELECT version, name, checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, fmt.Errorf("ler o histórico de migrations: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	applied := 0
	for rows.Next() {
		var got Migration
		if err := rows.Scan(&got.Version, &got.Name, &got.checksum); err != nil {
			return nil, fmt.Errorf("ler o histórico de migrations: %w", err)
		}
		if want := applied + 1; got.Version != want {
			return nil, fmt.Errorf("%w: o banco registra a %s, mas falta a %04d", ErrMigrationGap, got, want)
		}
		if applied == len(known) {
			return nil, fmt.Errorf("%w: a migration %s não existe neste programa", ErrDatabaseNewer, got)
		}
		if want := known[applied]; got.checksum != want.checksum {
			return nil, fmt.Errorf("%w: %s (resumo no banco %s, no programa %s); "+
				"uma migration publicada nunca é editada, corrija com uma nova",
				ErrMigrationChanged, want, got.checksum, want.checksum)
		}
		applied++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ler o histórico de migrations: %w", err)
	}
	return known[applied:], nil
}

// Migrate aplica as migrations pendentes, em ordem, cada uma em uma transação, e
// devolve as que aplicou. Se uma falhar, ela é desfeita por inteiro e as
// seguintes não rodam. Não copia o banco: antes dela, quem chama usa Backup.
func (db *DB) Migrate(ctx context.Context) (applied []Migration, err error) {
	// Conexão própria, com as chaves estrangeiras desligadas: recriar uma
	// tabela, única forma de mudar uma restrição no SQLite, apagaria em cascata
	// as linhas que apontam para ela. Cada migration confere as chaves antes de
	// confirmar.
	conn, err := openPool(ctx, dsn(db.path, "foreign_keys(OFF)"), 1)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	if _, err := conn.ExecContext(ctx, createHistorySQL); err != nil {
		return nil, fmt.Errorf("criar o histórico de migrations: %w", err)
	}
	for {
		m, err := db.applyNext(ctx, conn)
		if err != nil {
			return applied, err
		}
		if m == nil {
			return applied, nil
		}
		applied = append(applied, *m)
	}
}

// applyNext aplica a primeira migration pendente e a devolve; sem pendente,
// devolve nil. A lista é relida dentro da transação de escrita, para dois
// processos (serviço e CLI) não aplicarem a mesma migration.
func (db *DB) applyNext(ctx context.Context, conn *sql.DB) (_ *Migration, err error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("iniciar a migration: %w", err)
	}
	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			err = errors.Join(err, rbErr)
		}
	}()

	todo, err := pending(ctx, tx, db.migrations)
	if err != nil || len(todo) == 0 {
		return nil, err
	}
	m := todo[0]
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return nil, fmt.Errorf("aplicar a migration %s: %w", m, err)
	}
	if err := checkForeignKeys(ctx, tx); err != nil {
		return nil, fmt.Errorf("aplicar a migration %s: %w", m, err)
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)",
		m.Version, m.Name, m.checksum, formatTime(db.clock.Now())); err != nil {
		return nil, fmt.Errorf("registrar a migration %s: %w", m, err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("confirmar a migration %s: %w", m, err)
	}
	return &m, nil
}

// checkForeignKeys falha se alguma linha aponta para outra que não existe.
func checkForeignKeys(ctx context.Context, q querier) (err error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT "table", "parent" FROM pragma_foreign_key_check`)
	if err != nil {
		return fmt.Errorf("conferir chaves estrangeiras: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	var broken []string
	for rows.Next() {
		var table, parent string
		if err := rows.Scan(&table, &parent); err != nil {
			return fmt.Errorf("conferir chaves estrangeiras: %w", err)
		}
		broken = append(broken, table+" para "+parent)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("conferir chaves estrangeiras: %w", err)
	}
	if len(broken) > 0 {
		return fmt.Errorf("chave estrangeira sem correspondência: %s", strings.Join(broken, ", "))
	}
	return nil
}
