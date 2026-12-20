package forwarding

import "errors"

// Sentinel errors returned by the domain.
var (
	// ErrAliasTaken means an alias is already held by another key.
	ErrAliasTaken = errors.New("alias already taken")
	// ErrAmbiguousAlias means an alias matches entries on several hosts.
	ErrAmbiguousAlias = errors.New("ambiguous alias")
	// ErrUnknownTarget means a target could not be resolved.
	ErrUnknownTarget = errors.New("unknown target")
	// ErrInvalidHost means a host failed validation.
	ErrInvalidHost = errors.New("invalid host")
	// ErrInvalidPort means a port failed validation.
	ErrInvalidPort = errors.New("invalid port")
	// ErrInvalidAlias means an alias failed validation.
	ErrInvalidAlias = errors.New("invalid alias")
	// ErrNoTargets means no targets were given.
	ErrNoTargets = errors.New("no targets given")
	// ErrActive means the operation needs the forward to be inactive.
	ErrActive = errors.New("forward is active")
)
