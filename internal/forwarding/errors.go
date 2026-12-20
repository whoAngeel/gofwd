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
	// ErrInvalidProfile means a profile name failed validation.
	ErrInvalidProfile = errors.New("invalid profile")
	// ErrUnknownProfile means a profile could not be found.
	ErrUnknownProfile = errors.New("unknown profile")
	// ErrAmbiguousProfile means a profile name exists on several hosts.
	ErrAmbiguousProfile = errors.New("ambiguous profile")
	// ErrNoTargets means no targets were given.
	ErrNoTargets = errors.New("no targets given")
	// ErrActive means the operation needs the forward to be inactive.
	ErrActive = errors.New("forward is active")
)
