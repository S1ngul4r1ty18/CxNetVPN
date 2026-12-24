// Package storetest entrega bancos descartáveis para os testes (spec 011,
// RF-14).
package storetest

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/S1ngul4r1ty18/CxNetVPN/internal/store"
)

// Now é o instante do relógio usado por New.
var Now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return Now }

// New devolve um banco novo, em arquivo temporário, com todas as migrations
// aplicadas. O banco é fechado e apagado ao fim do teste.
func New(t testing.TB) *store.DB {
	t.Helper()

	db, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "test.db"), fixedClock{})
	if err != nil {
		t.Fatalf("criar o banco de teste: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("fechar o banco de teste: %v", err)
		}
	})
	if _, err := db.Migrate(t.Context()); err != nil {
		t.Fatalf("aplicar as migrations: %v", err)
	}
	return db
}
