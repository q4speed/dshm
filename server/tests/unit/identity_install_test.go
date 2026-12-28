package unit_test

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/service"
)

type installCapture struct {
	id      uuid.UUID
	request string
	hash    string
	calls   int
}

func (s *installCapture) CreateInitialAdmin(_ context.Context, requestID string, id uuid.UUID, hash string) error {
	s.id, s.request, s.hash = id, requestID, hash
	s.calls++
	return domain.ErrInitialized
}

func TestAdminSetupDoesNotPersistInvalidOrRawInput(t *testing.T) {
	var store installCapture
	installer := service.Installer{Store: &store}
	const input = "TestInput1!"
	if !errors.Is(installer.Initialize(t.Context(), input, "different"), domain.ErrMismatch) || store.calls != 0 {
		t.Fatal("mismatched password reached storage")
	}
	if !errors.Is(installer.Initialize(t.Context(), "", ""), domain.ErrLength) || store.calls != 0 {
		t.Fatal("missing password reached storage")
	}

	for range 2 {
		previous := store
		if !errors.Is(installer.Initialize(t.Context(), input, input), domain.ErrInitialized) {
			t.Fatal("storage error did not reach caller")
		}
		if store.id.Version() != 7 || previous.id == store.id {
			t.Fatal("expected fresh UUID v7")
		}
		if _, err := hex.DecodeString(store.request); err != nil || len(store.request) != 32 || previous.request == store.request {
			t.Fatal("expected new audit request ID")
		}
		if !strings.HasPrefix(store.hash, "$argon2id$") || strings.Contains(store.hash, input) || store.hash == previous.hash {
			t.Fatal("expected independently salted encoded credential")
		}
	}
}
