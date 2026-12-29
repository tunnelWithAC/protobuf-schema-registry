package registryclient

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestURL(t *testing.T) {
	t.Setenv("PSR_REGISTRY", "")
	if got := URL(""); got != DefaultURL {
		t.Errorf("URL(\"\") = %q, want default", got)
	}
	t.Setenv("PSR_REGISTRY", "http://env:1")
	if got := URL(""); got != "http://env:1" {
		t.Errorf("URL(\"\") = %q, want env", got)
	}
	if got := URL("http://flag:2"); got != "http://flag:2" {
		t.Errorf("URL(flag) = %q, want flag", got)
	}
}

func TestDownload(t *testing.T) {
	data := tarball(t, map[string]string{"a.proto": "x"})
	sha := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/packages/acme/greeting/versions/0.1.0" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-PSR-SHA256", sha)
		w.Write(data)
	}))
	defer srv.Close()

	got, sum, err := Download(context.Background(), srv.URL, "acme/greeting", "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) || len(sum) != 64 {
		t.Fatalf("unexpected download: %d bytes, sum %q", len(got), sum)
	}

	sha = strings.Repeat("0", 64)
	if _, _, err := Download(context.Background(), srv.URL, "acme/greeting", "0.1.0"); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}

	if _, _, err := Download(context.Background(), srv.URL, "acme/greeting", "9.9.9"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExtract(t *testing.T) {
	dest := t.TempDir()
	if err := Extract(tarball(t, map[string]string{"acme/v1/a.proto": "syntax"}), dest); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "acme", "v1", "a.proto")); err != nil || string(b) != "syntax" {
		t.Fatalf("extracted file = %q, %v", b, err)
	}

	// psr.json describes the package; it is skipped rather than extracted or rejected.
	dest = t.TempDir()
	if err := Extract(tarball(t, map[string]string{"psr.json": "{}", "a.proto": "syntax"}), dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "psr.json")); !os.IsNotExist(err) {
		t.Errorf("psr.json was extracted (stat err = %v)", err)
	}

	for _, bad := range []string{"../escape.proto", "/abs.proto", "a/../../b.proto", "evil.sh", "sub/psr.json"} {
		dest := t.TempDir()
		if err := Extract(tarball(t, map[string]string{bad: "x"}), dest); err == nil {
			t.Errorf("Extract accepted %q", bad)
		}
	}
}

func TestGetVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/packages/acme/greeting/versions" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"name":"acme/greeting","versions":[
			{"name":"acme/greeting","version":"0.1.0","sha256":"aaa","dependencies":{}},
			{"name":"acme/greeting","version":"0.2.0","sha256":"bbb","dependencies":{"acme/common":{"version":"1.0.0","sha256":"ccc"}}}]}`))
	}))
	defer srv.Close()

	v, err := GetVersion(context.Background(), srv.URL, "acme/greeting", "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if v.SHA256 != "bbb" || v.Dependencies["acme/common"] != (Dependency{Version: "1.0.0", SHA256: "ccc"}) {
		t.Fatalf("GetVersion = %+v", v)
	}
	if _, err := GetVersion(context.Background(), srv.URL, "acme/greeting", "9.9.9"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown version: expected ErrNotFound, got %v", err)
	}
	if _, err := GetVersion(context.Background(), srv.URL, "acme/missing", "0.1.0"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown package: expected ErrNotFound, got %v", err)
	}
}
