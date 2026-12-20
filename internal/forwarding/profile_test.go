package forwarding_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestProfile_Validate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		wantErr bool
	}{
		{in: "app"},
		{in: "a"},
		{in: "0day"},
		{in: "my-app_2"},
		{in: "abcdefghijklmnopqrstuvwxyz012345"}, // 32 chars
		{in: "", wantErr: true},
		{in: "abcdefghijklmnopqrstuvwxyz0123456", wantErr: true}, // 33 chars
		{in: "-app", wantErr: true},
		{in: "_app", wantErr: true},
		{in: "App", wantErr: true},
		{in: "my app", wantErr: true},
		{in: "app@", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			err := forwarding.Profile(tc.in).Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate(%q) = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if err != nil && !errors.Is(err, forwarding.ErrInvalidProfile) {
				t.Errorf("err = %v, want ErrInvalidProfile", err)
			}
		})
	}
}

func TestParseProfileRef(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    forwarding.Profile
		wantOK  bool
		wantErr error
	}{
		{in: "@app", want: "app", wantOK: true},
		{in: "8080"},
		{in: "db"},
		{in: "host:@app"},
		{in: "@", wantOK: true, wantErr: forwarding.ErrInvalidProfile},
		{in: "@Bad", wantOK: true, wantErr: forwarding.ErrInvalidProfile},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, ok, err := forwarding.ParseProfileRef(tc.in)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("profile = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseHostProfileRef(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in       string
		wantHost forwarding.Host
		wantName forwarding.Profile
		wantOK   bool
		wantErr  error
	}{
		{in: "devvm:@app", wantHost: "devvm", wantName: "app", wantOK: true},
		{in: "user@host:@app", wantHost: "user@host", wantName: "app", wantOK: true},
		{in: "devvm:8080"},
		{in: "@app"},
		{in: "db"},
		{in: "-x:@app", wantOK: true, wantErr: forwarding.ErrInvalidHost},
		{in: ":@app", wantOK: true, wantErr: forwarding.ErrInvalidHost},
		{in: "devvm:@Bad", wantOK: true, wantErr: forwarding.ErrInvalidProfile},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			h, p, ok, err := forwarding.ParseHostProfileRef(tc.in)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if h != tc.wantHost || p != tc.wantName {
				t.Errorf("got (%q, %q), want (%q, %q)", h, p, tc.wantHost, tc.wantName)
			}
		})
	}
}

func TestBook_Profiles(t *testing.T) {
	t.Parallel()
	b := forwarding.NewBook()

	if err := b.SaveProfile("h", "app", nil); !errors.Is(err, forwarding.ErrNoTargets) {
		t.Errorf("empty save err = %v, want ErrNoTargets", err)
	}
	if err := b.SaveProfile("h", "Bad", []forwarding.Port{80}); !errors.Is(err, forwarding.ErrInvalidProfile) {
		t.Errorf("bad name err = %v, want ErrInvalidProfile", err)
	}
	if err := b.SaveProfile("h", "app", []forwarding.Port{0}); !errors.Is(err, forwarding.ErrInvalidPort) {
		t.Errorf("bad port err = %v, want ErrInvalidPort", err)
	}

	in := []forwarding.Port{8080, 80, 8080}
	if err := b.SaveProfile("h", "app", in); err != nil {
		t.Fatalf("SaveProfile: %v", err)
	}
	if !slices.Equal(in, []forwarding.Port{8080, 80, 8080}) {
		t.Errorf("input slice modified: %v", in)
	}
	got, ok := b.Profile("h", "app")
	if !ok || !slices.Equal(got, []forwarding.Port{80, 8080}) {
		t.Fatalf("Profile = %v ok=%v, want [80 8080]", got, ok)
	}
	got[0] = 1 // must not alias internal state
	if again, _ := b.Profile("h", "app"); again[0] != 80 {
		t.Error("Profile returned an aliased slice")
	}

	snap := b.Snapshot()
	if err := b.SaveProfile("h", "app", []forwarding.Port{1}); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	if !slices.Equal(snap.Profiles["h"]["app"], []forwarding.Port{80, 8080}) {
		t.Errorf("snapshot aliased the book: %v", snap.Profiles["h"]["app"])
	}

	restored, err := forwarding.RestoreBook(snap)
	if err != nil {
		t.Fatalf("RestoreBook: %v", err)
	}
	if !restored.Snapshot().Equal(snap) {
		t.Error("restored book differs from snapshot")
	}

	if err := b.RemoveProfile("h", "app"); err != nil {
		t.Fatalf("RemoveProfile: %v", err)
	}
	if err := b.RemoveProfile("h", "app"); !errors.Is(err, forwarding.ErrUnknownProfile) {
		t.Errorf("second remove err = %v, want ErrUnknownProfile", err)
	}
	if n := len(b.Snapshot().Profiles); n != 0 {
		t.Errorf("empty host map kept: %d hosts", n)
	}
}

func TestBook_ResolveProfile(t *testing.T) {
	t.Parallel()
	b := forwarding.NewBook()
	for _, s := range []struct {
		h forwarding.Host
		n forwarding.Profile
	}{{"a", "app"}, {"b", "app"}, {"b", "web"}} {
		if err := b.SaveProfile(s.h, s.n, []forwarding.Port{80}); err != nil {
			t.Fatalf("SaveProfile: %v", err)
		}
	}
	tests := []struct {
		name     string
		profile  forwarding.Profile
		wantHost forwarding.Host
		wantErr  error
	}{
		{name: "unique", profile: "web", wantHost: "b"},
		{name: "ambiguous", profile: "app", wantErr: forwarding.ErrAmbiguousProfile},
		{name: "unknown", profile: "nope", wantErr: forwarding.ErrUnknownProfile},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, err := b.ResolveProfile(tc.profile)
			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if h != tc.wantHost {
				t.Errorf("host = %q, want %q", h, tc.wantHost)
			}
		})
	}
}
