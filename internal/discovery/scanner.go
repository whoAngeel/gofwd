package discovery

import (
	"context"
	"errors"
	"fmt"

	"github.com/whoAngeel/gofwd/internal/forwarding"
	"github.com/whoAngeel/gofwd/internal/ports"
)

// Scanner lists remote listeners using whichever tool the host provides.
type Scanner struct {
	runner ports.RemoteRunner
}

var _ ports.RemoteScanner = (*Scanner)(nil)

// NewScanner returns a Scanner that runs commands through r.
func NewScanner(r ports.RemoteRunner) *Scanner { return &Scanner{runner: r} }

// Scan tries ss, then netstat, then lsof, returning the first that succeeds.
func (s *Scanner) Scan(ctx context.Context, h forwarding.Host) ([]forwarding.Listener, error) {
	attempts := []struct {
		cmd   string
		parse func(string) []forwarding.Listener
	}{
		{"ss -tlnpH", ParseSS},
		{"netstat -tlnp", ParseNetstat},
		{"lsof -nP -iTCP -sTCP:LISTEN", ParseLsof},
	}
	var errs []error
	for _, a := range attempts {
		if err := ctx.Err(); err != nil {
			errs = append(errs, fmt.Errorf("scanning %s: %w", h, err))
			break
		}
		out, err := s.runner.Run(ctx, h, a.cmd)
		if err != nil {
			errs = append(errs, fmt.Errorf("running %q on %s: %w", a.cmd, h, err))
			continue
		}
		return a.parse(out), nil
	}
	return nil, errors.Join(errs...)
}
