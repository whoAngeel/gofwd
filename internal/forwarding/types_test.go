package forwarding_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestHostValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		host    forwarding.Host
		wantErr error
	}{
		{"ssh_config name", "prod", nil},
		{"user at host", "deploy@10.0.0.5", nil},
		{"empty", "", forwarding.ErrInvalidHost},
		{"space inside", "my host", forwarding.ErrInvalidHost},
		{"tab inside", "my\thost", forwarding.ErrInvalidHost},
		{"newline inside", "host\n", forwarding.ErrInvalidHost},
		{"leading dash", "-oProxyCommand=x", forwarding.ErrInvalidHost},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.host.Validate()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate(%q) = %v, want %v", tc.host, err, tc.wantErr)
			}
		})
	}
}

func TestPortValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		port    forwarding.Port
		wantErr error
	}{
		{"min", 1, nil},
		{"typical", 8080, nil},
		{"max", 65535, nil},
		{"zero", 0, forwarding.ErrInvalidPort},
		{"negative", -1, forwarding.ErrInvalidPort},
		{"above max", 65536, forwarding.ErrInvalidPort},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.port.Validate()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate(%d) = %v, want %v", tc.port, err, tc.wantErr)
			}
		})
	}
}

func TestPortString(t *testing.T) {
	t.Parallel()
	if got := forwarding.Port(8080).String(); got != "8080" {
		t.Fatalf("String() = %q, want 8080", got)
	}
}

func TestAliasValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		alias   forwarding.Alias
		wantErr error
	}{
		{"simple", "api", nil},
		{"digits first", "1api", nil},
		{"with dash and underscore", "my-api_v2", nil},
		{"single char", "a", nil},
		{"exactly 32", forwarding.Alias(strings.Repeat("a", 32)), nil},
		{"empty", "", forwarding.ErrInvalidAlias},
		{"33 chars", forwarding.Alias(strings.Repeat("a", 33)), forwarding.ErrInvalidAlias},
		{"uppercase", "Api", forwarding.ErrInvalidAlias},
		{"leading dash", "-api", forwarding.ErrInvalidAlias},
		{"leading underscore", "_api", forwarding.ErrInvalidAlias},
		{"space", "my api", forwarding.ErrInvalidAlias},
		{"colon", "a:b", forwarding.ErrInvalidAlias},
		{"equals", "a=b", forwarding.ErrInvalidAlias},
		{"non ascii", "café", forwarding.ErrInvalidAlias},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.alias.Validate()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate(%q) = %v, want %v", tc.alias, err, tc.wantErr)
			}
		})
	}
}

func TestParseKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    forwarding.Key
		wantErr error
	}{
		{"simple", "prod:8080", forwarding.Key{Host: "prod", Remote: 8080}, nil},
		{"user at host", "me@box:22", forwarding.Key{Host: "me@box", Remote: 22}, nil},
		{"splits on last colon", "host:2222:8080", forwarding.Key{Host: "host:2222", Remote: 8080}, nil},
		{"no colon", "prod", forwarding.Key{}, forwarding.ErrUnknownTarget},
		{"empty host", ":8080", forwarding.Key{}, forwarding.ErrInvalidHost},
		{"host with dash prefix", "-h:80", forwarding.Key{}, forwarding.ErrInvalidHost},
		{"non numeric port", "prod:http", forwarding.Key{}, forwarding.ErrInvalidPort},
		{"empty port", "prod:", forwarding.Key{}, forwarding.ErrInvalidPort},
		{"port zero", "prod:0", forwarding.Key{}, forwarding.ErrInvalidPort},
		{"port too large", "prod:65536", forwarding.Key{}, forwarding.ErrInvalidPort},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := forwarding.ParseKey(tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseKey(%q) error = %v, want %v", tc.in, err, tc.wantErr)
			}
			if tc.wantErr == nil && got != tc.want {
				t.Fatalf("ParseKey(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestKeyStringRoundTrip(t *testing.T) {
	t.Parallel()

	keys := []forwarding.Key{
		{Host: "prod", Remote: 80},
		{Host: "me@box", Remote: 65535},
		{Host: "host:2222", Remote: 1},
	}
	for _, k := range keys {
		t.Run(k.String(), func(t *testing.T) {
			t.Parallel()
			got, err := forwarding.ParseKey(k.String())
			if err != nil {
				t.Fatalf("ParseKey(%q): %v", k.String(), err)
			}
			if got != k {
				t.Fatalf("round trip = %+v, want %+v", got, k)
			}
		})
	}
}

func TestPortMappingKey(t *testing.T) {
	t.Parallel()
	m := forwarding.PortMapping{Host: "h", Remote: 80, Local: 8080, Alias: "web"}
	if got, want := m.Key(), (forwarding.Key{Host: "h", Remote: 80}); got != want {
		t.Fatalf("Key() = %+v, want %+v", got, want)
	}
}

func TestStatusString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status forwarding.Status
		want   string
	}{
		{forwarding.StatusUp, "up"},
		{forwarding.StatusStale, "stale"},
		{forwarding.StatusDown, "down"},
		{forwarding.Status(99), "unknown"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			if got := tc.status.String(); got != tc.want {
				t.Fatalf("String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		want    forwarding.Target
		wantErr error
	}{
		{"port only", "8080", forwarding.Target{Port: 8080}, nil},
		{"alias only", "api", forwarding.Target{Alias: "api"}, nil},
		{"port and alias", "8080=api", forwarding.Target{Port: 8080, Alias: "api"}, nil},
		{"empty", "", forwarding.Target{}, forwarding.ErrUnknownTarget},
		{"missing port", "=api", forwarding.Target{}, forwarding.ErrInvalidPort},
		{"missing alias", "8080=", forwarding.Target{}, forwarding.ErrInvalidAlias},
		{"port zero", "0", forwarding.Target{}, forwarding.ErrInvalidPort},
		{"port too large", "65536", forwarding.Target{}, forwarding.ErrInvalidPort},
		{"port zero with alias", "0=api", forwarding.Target{}, forwarding.ErrInvalidPort},
		{"non numeric port with alias", "web=api", forwarding.Target{}, forwarding.ErrInvalidPort},
		{"uppercase alias", "Bad", forwarding.Target{}, forwarding.ErrInvalidAlias},
		{"uppercase alias with port", "8080=Bad", forwarding.Target{}, forwarding.ErrInvalidAlias},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := forwarding.ParseTarget(tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseTarget(%q) error = %v, want %v", tc.in, err, tc.wantErr)
			}
			if tc.wantErr == nil && got != tc.want {
				t.Fatalf("ParseTarget(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestCandidates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		remote forwarding.Port
		want   []forwarding.Port
	}{
		{"normal", 8080, []forwarding.Port{8080, 18080}},
		{"low port", 22, []forwarding.Port{22, 10022}},
		{"boundary fits", 55535, []forwarding.Port{55535, 65535}},
		{"boundary overflows", 55536, []forwarding.Port{55536}},
		{"max port", 65535, []forwarding.Port{65535}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := forwarding.Candidates(tc.remote)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("Candidates(%d) = %v, want %v", tc.remote, got, tc.want)
			}
		})
	}
}
