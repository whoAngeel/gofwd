package state_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/whoAngeel/gofwd/internal/adapters/state"
	"github.com/whoAngeel/gofwd/internal/forwarding"
)

func sampleBook(t *testing.T) *forwarding.Book {
	t.Helper()
	b := forwarding.NewBook()
	entries := []struct {
		host   forwarding.Host
		remote forwarding.Port
		local  forwarding.Port
		alias  forwarding.Alias
		active bool
	}{
		{host: "alpha", remote: 8080, local: 18080, alias: "api", active: true},
		{host: "alpha", remote: 5432, local: 5432, active: true},
		{host: "user@beta", remote: 80, local: 8081, alias: "api"},
	}
	for _, e := range entries {
		k := forwarding.Key{Host: e.host, Remote: e.remote}
		if err := b.Assign(k, e.local); err != nil {
			t.Fatalf("Assign(%s): %v", k, err)
		}
		if e.alias != "" {
			if err := b.SetAlias(k, e.alias); err != nil {
				t.Fatalf("SetAlias(%s): %v", k, err)
			}
		}
		if e.active {
			b.MarkActive(k)
		}
	}
	return b
}

func TestLoad_MissingFileReturnsEmptyBook(t *testing.T) {
	t.Parallel()
	s := state.NewJSONStore(filepath.Join(t.TempDir(), "nope", "state.json"))

	b, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if b == nil {
		t.Fatal("Load returned nil book")
	}
	if len(b.Mappings()) != 0 || len(b.Active()) != 0 {
		t.Errorf("book not empty: %+v", b.Mappings())
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	t.Parallel()
	s := state.NewJSONStore(filepath.Join(t.TempDir(), "state.json"))
	orig := sampleBook(t)

	if err := s.Save(context.Background(), orig); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !reflect.DeepEqual(got.Mappings(), orig.Mappings()) {
		t.Errorf("mappings = %+v, want %+v", got.Mappings(), orig.Mappings())
	}
	if !reflect.DeepEqual(got.Active(), orig.Active()) {
		t.Errorf("active = %+v, want %+v", got.Active(), orig.Active())
	}
	m, ok := got.Mapping(forwarding.Key{Host: "alpha", Remote: 8080})
	if !ok || m.Local != 18080 || m.Alias != "api" {
		t.Errorf("alpha:8080 = %+v ok=%v", m, ok)
	}
	if got.IsActive(forwarding.Key{Host: "user@beta", Remote: 80}) {
		t.Error("user@beta:80 should not be active")
	}
}

func TestSaveLoad_RoundTripWithProfiles(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	s := state.NewJSONStore(path)
	orig := sampleBook(t)
	if err := orig.SaveProfile("alpha", "app", []forwarding.Port{5432, 8080, 5432}); err != nil {
		t.Fatalf("SaveProfile: %v", err)
	}
	if err := orig.SaveProfile("user@beta", "web", []forwarding.Port{80}); err != nil {
		t.Fatalf("SaveProfile: %v", err)
	}

	if err := s.Save(context.Background(), orig); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got.Profiles(), orig.Profiles()) {
		t.Errorf("profiles = %+v, want %+v", got.Profiles(), orig.Profiles())
	}
	ports, ok := got.Profile("alpha", "app")
	if !ok || !reflect.DeepEqual(ports, []forwarding.Port{5432, 8080}) {
		t.Errorf("alpha/app = %v ok=%v, want [5432 8080]", ports, ok)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var shape struct {
		Profiles map[string]map[string][]int `json:"profiles"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !reflect.DeepEqual(shape.Profiles["alpha"]["app"], []int{5432, 8080}) {
		t.Errorf("profiles JSON = %+v\n%s", shape.Profiles, raw)
	}
}

func TestSave_OmitsProfilesWhenNone(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewJSONStore(path).Save(context.Background(), sampleBook(t)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), `"profiles"`) {
		t.Errorf("profiles key must be omitted when empty:\n%s", raw)
	}
}

func TestLoad_Version1ThenSaveWritesVersion2(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	v1 := `{"version": 1, "mappings": {"h:80": {"local": 80, "alias": "web"}}, "active": ["h:80"]}`
	if err := os.WriteFile(path, []byte(v1), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	s := state.NewJSONStore(path)

	b, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load v1: %v", err)
	}
	if got := b.Profiles(); len(got) != 0 {
		t.Errorf("profiles = %+v, want none", got)
	}
	if m, ok := b.Mapping(forwarding.Key{Host: "h", Remote: 80}); !ok || m.Alias != "web" {
		t.Errorf("mapping = %+v ok=%v", m, ok)
	}

	if err := s.Save(context.Background(), b); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var got struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if got.Version != 2 {
		t.Errorf("version = %d, want 2", got.Version)
	}
}

func TestSave_CreatesDirAndRestrictsPermissions(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "a", "b")
	path := filepath.Join(dir, "state.json")
	s := state.NewJSONStore(path)

	if err := s.Save(context.Background(), sampleBook(t)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat file: %v", err)
	}
	if mode := fi.Mode().Perm(); mode != 0o600 {
		t.Errorf("file mode = %o, want 600", mode)
	}
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("Stat dir: %v", err)
	}
	if !di.IsDir() {
		t.Error("state dir not created")
	}
}

func TestSave_OverwriteKeepsMode(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	s := state.NewJSONStore(path)

	if err := s.Save(context.Background(), sampleBook(t)); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	if err := s.Save(context.Background(), forwarding.NewBook()); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := fi.Mode().Perm(); mode != 0o600 {
		t.Errorf("file mode = %o, want 600", mode)
	}
	got, err := s.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Mappings()) != 0 {
		t.Errorf("mappings = %+v, want empty after overwrite", got.Mappings())
	}
}

func TestSave_JSONShape(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	s := state.NewJSONStore(path)

	if err := s.Save(context.Background(), sampleBook(t)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("saved file is not valid JSON: %v\n%s", err, raw)
	}
	mappings := map[string]any{
		"alpha:8080":   map[string]any{"local": float64(18080), "alias": "api"},
		"alpha:5432":   map[string]any{"local": float64(5432)},
		"user@beta:80": map[string]any{"local": float64(8081), "alias": "api"},
	}
	want := map[string]any{
		"version":  float64(2),
		"mappings": mappings,
		"active":   []any{"alpha:5432", "alpha:8080"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON shape mismatch\n got: %v\nwant: %v\nraw:\n%s", got, want, raw)
	}
	if strings.Contains(string(raw), `"alias": ""`) {
		t.Error("empty alias must be omitted")
	}
}

func TestSave_EmptyBookWritesEmptyActiveList(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewJSONStore(path).Save(context.Background(), forwarding.NewBook()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if a, ok := got["active"].([]any); !ok || len(a) != 0 {
		t.Errorf("active = %#v, want empty array", got["active"])
	}
	if m, ok := got["mappings"].(map[string]any); !ok || len(m) != 0 {
		t.Errorf("mappings = %#v, want empty object", got["mappings"])
	}
}

func TestSave_LeavesNoTempFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := state.NewJSONStore(filepath.Join(dir, "state.json"))

	for range 3 {
		if err := s.Save(context.Background(), sampleBook(t)); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("dir contains %v, want only state.json", names)
	}
}

func TestLoad_InvalidContent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
	}{
		{name: "corrupt JSON", content: `{"version": 1, "mappings": `},
		{name: "not an object", content: `[1, 2, 3]`},
		{name: "empty file", content: ``},
		{name: "unknown version", content: `{"version": 3, "mappings": {}, "active": []}`},
		{name: "bad profile name", content: `{"version": 2, "mappings": {}, "active": [], "profiles": {"h": {"Bad Name": [80]}}}`},
		{name: "bad profile port", content: `{"version": 2, "mappings": {}, "active": [], "profiles": {"h": {"app": [0]}}}`},
		{name: "empty profile", content: `{"version": 2, "mappings": {}, "active": [], "profiles": {"h": {"app": []}}}`},
		{name: "missing version", content: `{"mappings": {}, "active": []}`},
		{name: "bad mapping key", content: `{"version": 1, "mappings": {"nocolon": {"local": 80}}, "active": []}`},
		{name: "bad local port", content: `{"version": 1, "mappings": {"h:80": {"local": 0}}, "active": []}`},
		{name: "bad alias", content: `{"version": 1, "mappings": {"h:80": {"local": 80, "alias": "Bad Alias"}}, "active": []}`},
		{name: "bad active key", content: `{"version": 1, "mappings": {}, "active": ["zzz"]}`},
		{name: "active without mapping", content: `{"version": 1, "mappings": {}, "active": ["h:80"]}`},
		{name: "duplicate alias on host", content: `{"version": 1, "mappings": {"h:80": {"local": 80, "alias": "x"}, "h:81": {"local": 81, "alias": "x"}}, "active": []}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "state.json")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			b, err := state.NewJSONStore(path).Load(context.Background())
			if err == nil {
				t.Fatalf("Load succeeded with %+v, want error", b)
			}
			if b != nil {
				t.Errorf("book = %+v, want nil on error", b)
			}
		})
	}
}

func TestLoad_UnreadablePathIsError(t *testing.T) {
	t.Parallel()
	// A directory at the state path is neither "missing" nor readable.
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if _, err := state.NewJSONStore(path).Load(context.Background()); err == nil {
		t.Fatal("Load succeeded on a directory, want error")
	}
}

func TestLoadSave_HonorCancelledContext(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	s := state.NewJSONStore(path)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := s.Load(ctx); err == nil {
		t.Error("Load with cancelled context: want error")
	}
	if err := s.Save(ctx, forwarding.NewBook()); err == nil {
		t.Error("Save with cancelled context: want error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("Save wrote a file despite cancelled context")
	}
}

func TestDefaultPath_HonorsXDGStateHome(t *testing.T) {
	// Not parallel: modifies the environment.
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	got, err := state.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if want := filepath.Join(dir, "gofwd", "state.json"); got != want {
		t.Errorf("DefaultPath = %q, want %q", got, want)
	}
}

func TestDefaultPath_FallsBackToHome(t *testing.T) {
	// Not parallel: modifies the environment.
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", home)

	got, err := state.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if want := filepath.Join(home, ".local", "state", "gofwd", "state.json"); got != want {
		t.Errorf("DefaultPath = %q, want %q", got, want)
	}
}
