// Package store é o acesso ao SQLite do painel: abertura do arquivo, migrations
// e cópia consistente. Todo SQL do sistema fica neste pacote, sempre com
// parâmetros. O esquema está descrito em database/sqlite/README.md.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // driver "sqlite", em Go puro

	"github.com/S1ngul4r1ty18/CxNetVPN/database/sqlite/migrations"
	"github.com/S1ngul4r1ty18/CxNetVPN/internal/core"
)

const (
	driverName = "sqlite"

	// maxReaders limita as leituras simultâneas; cada conexão tem o próprio
	// cache, e a VPS tem 1 GB de RAM.
	maxReaders = 4

	// timeFormat é o formato dos instantes no banco: ISO 8601, em UTC.
	timeFormat = "2006-01-02T15:04:05Z"
)

// DB é o banco aberto. Tem uma conexão de escrita, que põe em fila quem altera
// dados, e algumas de leitura, que não esperam a escrita (modo WAL).
type DB struct {
	path       string
	clock      core.Clock
	migrations []Migration
	write      *sql.DB
	read       *sql.DB
}

// Open abre um banco existente e confere o histórico de migrations, sem aplicar
// as pendentes: quem chama decide copiar o banco (Backup) antes de Migrate. Se o
// arquivo não existe, o erro satisfaz errors.Is(err, fs.ErrNotExist).
//
// Recusa abrir se uma migration já aplicada mudou de conteúdo, se há lacuna na
// numeração ou se o banco é de uma versão mais nova que o programa.
func Open(ctx context.Context, path string, clock core.Clock) (*DB, error) {
	return open(ctx, path, clock, migrations.FS)
}

// Create faz o mesmo que Open, mas cria o arquivo, legível só pelo dono, se ele
// não existir. O banco novo nasce vazio: falta chamar Migrate.
func Create(ctx context.Context, path string, clock core.Clock) (*DB, error) {
	return create(ctx, path, clock, migrations.FS)
}

func create(ctx context.Context, path string, clock core.Clock, source fs.FS) (*DB, error) {
	if path == "" {
		return nil, errors.New("caminho do banco vazio")
	}
	// Criar aqui, e não deixar para o SQLite, garante a permissão 0600; os
	// arquivos -wal e -shm herdam a do banco.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- o caminho vem da configuração
	if err != nil {
		return nil, fmt.Errorf("criar o banco: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("criar o banco: %w", err)
	}
	return open(ctx, path, clock, source)
}

func open(ctx context.Context, path string, clock core.Clock, source fs.FS) (_ *DB, err error) {
	if path == "" {
		return nil, errors.New("caminho do banco vazio")
	}
	list, err := loadMigrations(source)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("caminho do banco: %w", err)
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("abrir o banco: %w", err)
	}

	db := &DB{path: abs, clock: clock, migrations: list}
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()

	// A escrita abre primeiro: é ela que põe o arquivo em modo WAL.
	db.write, err = openPool(ctx, dsn(abs, "journal_mode(WAL)", "foreign_keys(ON)"), 1)
	if err != nil {
		return nil, err
	}
	db.read, err = openPool(ctx, dsn(abs, "foreign_keys(ON)", "query_only(ON)"), maxReaders)
	if err != nil {
		return nil, err
	}
	if _, err := db.Pending(ctx); err != nil {
		return nil, err
	}
	return db, nil
}

// dsn monta o endereço de conexão. O caminho é escapado, então um "?" no nome
// do arquivo não vira parâmetro. As transações começam como escrita (BEGIN
// IMMEDIATE), para a espera pelo bloqueio respeitar o busy_timeout.
func dsn(path string, pragmas ...string) string {
	params := url.Values{"_txlock": {"immediate"}}
	params["_pragma"] = append([]string{"busy_timeout(5000)", "synchronous(NORMAL)"}, pragmas...)
	u := url.URL{Scheme: "file", Path: path, RawQuery: params.Encode()}
	return u.String()
}

func openPool(ctx context.Context, dsn string, conns int) (*sql.DB, error) {
	pool, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir o banco: %w", err)
	}
	pool.SetMaxOpenConns(conns)
	pool.SetMaxIdleConns(conns)
	if err := pool.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("abrir o banco: %w", err), pool.Close())
	}
	return pool, nil
}

// Close fecha as conexões.
func (db *DB) Close() error {
	var errs []error
	// A escrita fecha por último, para o SQLite recolher os arquivos do WAL.
	for _, pool := range []*sql.DB{db.read, db.write} {
		if pool != nil {
			errs = append(errs, pool.Close())
		}
	}
	return errors.Join(errs...)
}

// Backup grava em dst uma cópia consistente do banco, legível só pelo dono, sem
// interromper o uso. Recusa sobrescrever um arquivo existente e não deixa cópia
// pela metade em caso de erro.
func (db *DB) Backup(ctx context.Context, dst string) (err error) {
	abs, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("caminho da cópia: %w", err)
	}
	// O VACUUM INTO aceita um arquivo vazio como destino.
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600) // #nosec G304 -- o caminho vem do operador
	if err != nil {
		return fmt.Errorf("criar a cópia do banco: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("fechar a cópia do banco: %w", closeErr)
		}
		if err != nil {
			err = errors.Join(err, os.Remove(abs))
		}
	}()

	if _, err := db.write.ExecContext(ctx, "VACUUM INTO ?", abs); err != nil {
		return fmt.Errorf("copiar o banco: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("gravar a cópia do banco em disco: %w", err)
	}
	return nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeFormat)
}
