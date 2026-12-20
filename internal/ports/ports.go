// Package ports declares the interfaces the application layer depends on.
//
// A future native adapter ("sshnative", built on golang.org/x/crypto/ssh)
// would implement Tunneler and RemoteRunner without the system ssh binary.
package ports

import (
	"context"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

// Tunneler manages SSH port forwards.
type Tunneler interface {
	// Forward opens a -L forward, starting the host's master connection if needed.
	Forward(ctx context.Context, m forwarding.PortMapping) error
	// Cancel closes a single forward.
	Cancel(ctx context.Context, m forwarding.PortMapping) error
	// Alive reports whether the host's master connection responds.
	Alive(ctx context.Context, h forwarding.Host) (bool, error)
	// Shutdown closes the master connection and all its forwards.
	Shutdown(ctx context.Context, h forwarding.Host) error
}

// RemoteRunner runs a command on a remote host and returns its stdout.
type RemoteRunner interface {
	Run(ctx context.Context, h forwarding.Host, cmd string) (string, error)
}

// RemoteScanner lists TCP listeners on a remote host.
type RemoteScanner interface {
	Scan(ctx context.Context, h forwarding.Host) ([]forwarding.Listener, error)
}

// StateStore persists the Book.
type StateStore interface {
	// Load reads the book without locking; it never observes a partial write.
	Load(ctx context.Context) (*forwarding.Book, error)
	Save(ctx context.Context, b *forwarding.Book) error
	// Update atomically loads the book, applies fn and saves it, holding the
	// state lock throughout. The book is saved only when fn returns nil.
	Update(ctx context.Context, fn func(*forwarding.Book) error) error
}

// PortProber checks local port availability.
type PortProber interface {
	// IsFree reports whether p can be bound locally.
	IsFree(ctx context.Context, p forwarding.Port) bool
	// AnyFree returns an OS-assigned free local port.
	AnyFree(ctx context.Context) (forwarding.Port, error)
}
