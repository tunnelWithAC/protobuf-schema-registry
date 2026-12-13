package publish

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
)

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testManifest(t *testing.T) *manifest.Manifest {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "proto", "acme", "greeting", "v1", "greeting.proto"), `syntax = "proto3";`)
	writeFile(t, filepath.Join(dir, "proto", "acme", "greeting", "v1", "types.proto"), `syntax = "proto3";`)
	writeFile(t, filepath.Join(dir, "proto", "README.md"), "not a proto")
	return &manifest.Manifest{
		Dir:     dir,
		Package: manifest.PackageConfig{Name: "acme/greeting", Version: "0.1.0", Description: "demo", ProtoDir: "proto"},
	}
}

func tarNames(t *testing.T, data []byte) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
	}
	sort.Strings(names)
	return names
}

func TestPack(t *testing.T) {
	m := testManifest(t)
	data, err := Pack(m)
	if err != nil {
		t.Fatal(err)
	}
	got := tarNames(t, data)
	want := []string{"acme/greeting/v1/greeting.proto", "acme/greeting/v1/types.proto"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tarball entries = %v, want %v", got, want)
	}

	again, _ := Pack(m)
	if !bytes.Equal(data, again) {
		t.Error("Pack is not deterministic")
	}
}

func TestPackNoProtos(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "proto"), 0o755)
	m := &manifest.Manifest{Dir: dir, Package: manifest.PackageConfig{ProtoDir: "proto"}}
	if _, err := Pack(m); err == nil {
		t.Fatal("expected error for empty proto_dir")
	}
}

func TestPublish(t *testing.T) {
	var gotPath, gotDesc string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotDesc = r.URL.Path, r.Header.Get("X-PSR-Description")
		if r.Method != http.MethodPut {
			t.Errorf("method = %s", r.Method)
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"name":"acme/greeting","version":"0.1.0","sha256":"abc","size":3}`))
	}))
	defer srv.Close()

	m := testManifest(t)
	res, err := Publish(context.Background(), srv.URL+"/", m, []byte("tgz"))
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/packages/acme/greeting/versions/0.1.0" || gotDesc != "demo" {
		t.Fatalf("request path=%q desc=%q", gotPath, gotDesc)
	}
	if res.SHA256 != "abc" {
		t.Fatalf("result = %+v", res)
	}
}

func TestPublishConflictAndErrors(t *testing.T) {
	status := http.StatusConflict
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(`{"error":"package contains no .proto files"}`))
	}))
	defer srv.Close()
	m := testManifest(t)

	if _, err := Publish(context.Background(), srv.URL, m, nil); !errors.Is(err, ErrAlreadyPublished) {
		t.Fatalf("expected ErrAlreadyPublished, got %v", err)
	}

	status = http.StatusBadRequest
	_, err := Publish(context.Background(), srv.URL, m, nil)
	if err == nil || !strings.Contains(err.Error(), "no .proto files") {
		t.Fatalf("expected server error message, got %v", err)
	}

	m.Package.Version = ""
	if _, err := Publish(context.Background(), srv.URL, m, nil); err == nil {
		t.Fatal("expected error when version is missing")
	}
}
