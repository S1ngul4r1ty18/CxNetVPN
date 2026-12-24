package storetest_test

import (
	"testing"

	"github.com/S1ngul4r1ty18/CxNetVPN/internal/store/storetest"
)

func TestNewIsFullyMigrated(t *testing.T) {
	pending, err := storetest.New(t).Pending(t.Context())
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("migrations pendentes em banco de teste: %v", pending)
	}
}
