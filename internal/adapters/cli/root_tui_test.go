package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestBareRootOpensTUIOnTerminal(t *testing.T) {
	tests := []struct {
		name         string
		isTerminal   func() bool
		wantTUICalls int
		wantHelp     bool
	}{
		{name: "terminal", isTerminal: func() bool { return true }, wantTUICalls: 1},
		{name: "not a terminal", isTerminal: func() bool { return false }, wantHelp: true},
		{name: "no detector", isTerminal: nil, wantHelp: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls int
			var watch bool
			root := NewRoot(Deps{
				TUI: func(_ context.Context, w bool) error {
					calls++
					watch = w
					return nil
				},
				IsTerminal: tt.isTerminal,
			})
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(nil)
			if err := root.Execute(); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if calls != tt.wantTUICalls {
				t.Errorf("TUI calls = %d, want %d", calls, tt.wantTUICalls)
			}
			if calls == 1 && !watch {
				t.Error("bare gofwd must start the TUI with watch on")
			}
			if got := strings.Contains(out.String(), "Available Commands"); got != tt.wantHelp {
				t.Errorf("help printed = %v, want %v:\n%s", got, tt.wantHelp, out.String())
			}
		})
	}
}

func TestRootUnknownCommandStillFails(t *testing.T) {
	called := false
	root := NewRoot(Deps{
		TUI:        func(context.Context, bool) error { called = true; return nil },
		IsTerminal: func() bool { return true },
	})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"bogus"})
	if err := root.Execute(); err == nil {
		t.Fatal("unknown command must return an error")
	}
	if called {
		t.Error("TUI must not start for an unknown command")
	}
}
