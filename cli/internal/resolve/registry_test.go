package resolve

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
)

func greetingTarball(t *testing.T) []byte {
	t.Helper()
	body := `syntax = "proto3"; package acme.greeting.v1;`
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "acme/greeting/v1/greeting.proto", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write([]byte(body))
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// fakeRegistry serves acme/greeting@0.1.0 and counts download requests.
func fakeRegistry(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	data := greetingTarball(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/packages/acme/greeting/versions/0.1.0" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func registryManifest(t *testing.T, dep manifest.Dependency) *manifest.Manifest {
	t.Helper()
	return &manifest.Manifest{
		Dir:          t.TempDir(),
		Dependencies: map[string]manifest.Dependency{"acme/greeting": dep},
	}
}

func TestInstall_RegistryDependency(t *testing.T) {
	srv, hits := fakeRegistry(t)
	m := registryManifest(t, manifest.Dependency{Version: "0.1.0"})
	cacheRoot := t.TempDir()

	resolved, err := Install(context.Background(), m, cacheRoot, srv.URL)
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if len(resolved) != 1 || resolved[0].Cached || resolved[0].Version != "0.1.0" {
		t.Fatalf("Install() = %+v, want one freshly downloaded dep", resolved)
	}
	wantDir := filepath.Join(cacheRoot, "acme/greeting", "0.1.0")
	if resolved[0].Dir != wantDir {
		t.Fatalf("Dir = %q, want %q", resolved[0].Dir, wantDir)
	}
	if _, err := os.Stat(filepath.Join(wantDir, "acme/greeting/v1/greeting.proto")); err != nil {
		t.Fatalf("expected extracted proto: %v", err)
	}

	// Second install is served from cache, even with the registry gone.
	srv.Close()
	resolved, err = Install(context.Background(), m, cacheRoot, srv.URL)
	if err != nil {
		t.Fatalf("cached Install() error = %v", err)
	}
	if !resolved[0].Cached || hits.Load() != 1 {
		t.Fatalf("expected cache hit without a second download, got %+v (hits=%d)", resolved[0], hits.Load())
	}
}

func TestInstall_RegistryDependencySelfHeals(t *testing.T) {
	srv, hits := fakeRegistry(t)
	m := registryManifest(t, manifest.Dependency{Version: "0.1.0"})
	cacheRoot := t.TempDir()

	if _, err := Install(context.Background(), m, cacheRoot, srv.URL); err != nil {
		t.Fatal(err)
	}
	// Simulate an interrupted/corrupted entry: marker gone, stray file left behind.
	dir := filepath.Join(cacheRoot, "acme/greeting", "0.1.0")
	os.Remove(filepath.Join(dir, completeMarker))
	writeFile(t, filepath.Join(dir, "stray.proto"), "garbage")

	resolved, err := Install(context.Background(), m, cacheRoot, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if resolved[0].Cached || hits.Load() != 2 {
		t.Fatalf("expected re-download, got %+v (hits=%d)", resolved[0], hits.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, "stray.proto")); !os.IsNotExist(err) {
		t.Fatalf("stale file survived self-heal: %v", err)
	}
}

func TestInstall_RegistryDependencyOverride(t *testing.T) {
	srv, _ := fakeRegistry(t)
	// The dependency's own registry wins over the default passed to Install.
	m := registryManifest(t, manifest.Dependency{Version: "0.1.0", Registry: srv.URL})
	if _, err := Install(context.Background(), m, t.TempDir(), "http://127.0.0.1:1"); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
}

func TestInstall_RegistryDependencyNotFound(t *testing.T) {
	srv, _ := fakeRegistry(t)
	m := registryManifest(t, manifest.Dependency{Version: "9.9.9"})
	cacheRoot := t.TempDir()
	if _, err := Install(context.Background(), m, cacheRoot, srv.URL); err == nil {
		t.Fatal("Install() error = nil, want not found")
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, "acme/greeting", "9.9.9")); !os.IsNotExist(err) {
		t.Fatalf("failed install left a cache entry: %v", err)
	}
}
