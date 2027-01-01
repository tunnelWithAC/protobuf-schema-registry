package integration

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"testing"
	"time"
)

var client = &http.Client{Timeout: 10 * time.Second}

// Dependency and Meta mirror the registry's JSON (storage.Dependency, storage.Meta).
type Dependency struct {
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Registry string `json:"registry,omitempty"`
}

type Meta struct {
	Name         string                `json:"name"`
	Version      string                `json:"version"`
	Description  string                `json:"description"`
	SHA256       string                `json:"sha256"`
	Size         int64                 `json:"size"`
	PublishedAt  time.Time             `json:"published_at"`
	Dependencies map[string]Dependency `json:"dependencies"`
}

type PackageSummary struct {
	Name        string    `json:"name"`
	Latest      string    `json:"latest"`
	Description string    `json:"description"`
	Versions    int       `json:"versions"`
	PublishedAt time.Time `json:"published_at"`
}

type file struct{ path, body string }

// manifestJSON is the root psr.json `psr publish` writes (see registry/internal/api/manifest.go).
func manifestJSON(t *testing.T, name, version string, deps map[string]Dependency) string {
	t.Helper()
	if deps == nil {
		deps = map[string]Dependency{}
	}
	b, err := json.Marshal(map[string]any{"name": name, "version": version, "dependencies": deps})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// tarball builds a package as `psr publish` would: a root psr.json plus files.
func tarball(t *testing.T, name, version string, deps map[string]Dependency, files ...file) []byte {
	t.Helper()
	return rawTarball(t, append([]file{{"psr.json", manifestJSON(t, name, version, deps)}}, files...)...)
}

// rawTarball builds a gzipped tar of exactly files, valid or not.
func rawTarball(t *testing.T, files ...file) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		hdr := &tar.Header{Name: f.path, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg, ModTime: time.Unix(0, 0)}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func versionURL(name, version string) string {
	return baseURL + "/v1/packages/" + name + "/versions/" + version
}

// do sends a request and returns the response with its body read and closed.
func do(t *testing.T, method, url string, body []byte, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: reading body: %v", method, url, err)
	}
	return resp, data
}

// put publishes tarball as name@version, returning the status and body.
func put(t *testing.T, name, version, description string, tarball []byte) (int, []byte) {
	t.Helper()
	h := http.Header{"Content-Type": {"application/gzip"}}
	if description != "" {
		h.Set("X-PSR-Description", description)
	}
	resp, body := do(t, http.MethodPut, versionURL(name, version), tarball, h)
	return resp.StatusCode, body
}

// publish publishes name@version and fails the test unless it returns 201.
func publish(t *testing.T, name, version, description string, tarball []byte) Meta {
	t.Helper()
	status, body := put(t, name, version, description, tarball)
	if status != http.StatusCreated {
		t.Fatalf("publish %s@%s = %d, want 201: %s", name, version, status, body)
	}
	var m Meta
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("publish %s@%s: decoding %s: %v", name, version, body, err)
	}
	return m
}

// getJSON GETs url, requires wantStatus and decodes the body into v (if non-nil).
func getJSON(t *testing.T, url string, wantStatus int, v any) {
	t.Helper()
	resp, body := do(t, http.MethodGet, url, nil, nil)
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET %s = %d, want %d: %s", url, resp.StatusCode, wantStatus, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("GET %s content-type = %q, want application/json", url, ct)
	}
	if v != nil {
		if err := json.Unmarshal(body, v); err != nil {
			t.Fatalf("GET %s: decoding %s: %v", url, body, err)
		}
	}
}

func versions(t *testing.T, name string) []Meta {
	t.Helper()
	var list struct {
		Name     string `json:"name"`
		Versions []Meta `json:"versions"`
	}
	getJSON(t, baseURL+"/v1/packages/"+name+"/versions", http.StatusOK, &list)
	if list.Name != name {
		t.Fatalf("versions name = %q, want %q", list.Name, name)
	}
	return list.Versions
}

// summaries lists every package, keyed by name.
func summaries(t *testing.T) map[string]PackageSummary {
	t.Helper()
	var list struct {
		Packages []PackageSummary `json:"packages"`
	}
	getJSON(t, baseURL+"/v1/packages", http.StatusOK, &list)
	out := make(map[string]PackageSummary, len(list.Packages))
	for _, p := range list.Packages {
		out[p.Name] = p
	}
	return out
}

func sha256hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sortedVersions(ms []Meta) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Version
	}
	sort.Strings(out)
	return out
}
