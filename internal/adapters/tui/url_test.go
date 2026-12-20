package tui

import (
	"testing"

	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name         string
		remote       forwarding.Port
		local        forwarding.Port
		wantDisplay  string
		wantOpenable string
	}{
		{"http dev server", 8080, 8080, "http://localhost:8080", "http://localhost:8080"},
		{"http remapped local", 3000, 13000, "http://localhost:13000", "http://localhost:13000"},
		{"https 443", 443, 10443, "https://localhost:10443", "https://localhost:10443"},
		{"https 8443", 8443, 8443, "https://localhost:8443", "https://localhost:8443"},
		{"postgres", 5432, 15432, "localhost:15432", ""},
		{"redis", 6379, 6379, "localhost:6379", ""},
		{"ssh", 22, 10022, "localhost:10022", ""},
		{"mysql", 3306, 3306, "localhost:3306", ""},
		{"mongo", 27017, 27017, "localhost:27017", ""},
		{"kafka", 9092, 9092, "localhost:9092", ""},
		{"nats", 4222, 4222, "localhost:4222", ""},
		{"neo4j bolt", 7687, 7687, "localhost:7687", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ep := classify(tt.remote, tt.local)
			if ep.Display != tt.wantDisplay || ep.URL != tt.wantOpenable {
				t.Errorf("classify(%d, %d) = %+v, want display %q url %q", tt.remote, tt.local, ep, tt.wantDisplay, tt.wantOpenable)
			}
			if ep.HTTP() != (tt.wantOpenable != "") {
				t.Errorf("HTTP() = %v", ep.HTTP())
			}
		})
	}
}
