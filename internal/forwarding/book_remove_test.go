package forwarding_test

import (
	"testing"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestBook_RemoveDeletesEntryAndActiveFlag(t *testing.T) {
	t.Parallel()
	b := forwarding.NewBook()
	k := forwarding.Key{Host: "h", Remote: 80}
	if err := b.Assign(k, 80); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	b.MarkActive(k)

	b.Remove(k)

	if _, ok := b.Mapping(k); ok {
		t.Error("mapping still present")
	}
	if b.IsActive(k) {
		t.Error("active flag still set")
	}
}

func TestBook_RemoveUnknownIsNoop(t *testing.T) {
	t.Parallel()
	b := forwarding.NewBook()
	k := forwarding.Key{Host: "h", Remote: 80}
	if err := b.Assign(k, 80); err != nil {
		t.Fatalf("Assign: %v", err)
	}

	b.Remove(forwarding.Key{Host: "h", Remote: 81})

	if len(b.Mappings()) != 1 {
		t.Errorf("mappings = %+v, want 1", b.Mappings())
	}
}
