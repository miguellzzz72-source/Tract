package providers

import (
	"errors"
	"testing"
)

type checkerStub struct {
	*stubProvider
	err   error
	calls int
}

func (c *checkerStub) Supports(Operation, string, string) error {
	c.calls++
	return c.err
}

func TestCheckSupport(t *testing.T) {
	// A provider without the optional contract is not refused.
	plain := &stubProvider{id: "plain"}
	if err := CheckSupport(plain, OperationInitiate, "PIX", "BRL"); err != nil {
		t.Fatalf("provider without checker refused: %v", err)
	}
	if err := CheckSupport(nil, OperationInitiate, "PIX", "BRL"); err != nil {
		t.Fatalf("nil provider refused: %v", err)
	}

	want := errors.New("unsupported rail")
	checker := &checkerStub{stubProvider: &stubProvider{id: "checker"}, err: want}
	if err := CheckSupport(checker, OperationInitiate, "CARD", "USD"); !errors.Is(err, want) {
		t.Fatalf("error = %v, want the checker's refusal", err)
	}
	if checker.calls != 1 {
		t.Fatalf("checker calls = %d, want 1", checker.calls)
	}
}
