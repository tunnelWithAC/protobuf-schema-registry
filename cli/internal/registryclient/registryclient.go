// Package registryclient talks to a PSR server over its HTTP API.
package registryclient

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DefaultURL is used when neither a --registry flag nor $PSR_REGISTRY is set.
const DefaultURL = "http://localhost:8080"

const envRegistry = "PSR_REGISTRY"

// maxDownload caps a downloaded package tarball, matching the server's upload limit.
const maxDownload = 10 << 20

// ErrNotFound is returned when the registry has no such package version.
var ErrNotFound = errors.New("not found in registry")

// URL picks the registry URL: explicit (e.g. a flag) wins, then $PSR_REGISTRY,
// then DefaultURL.
func URL(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := os.Getenv(envRegistry); v != "" {
		return v
	}
	return DefaultURL
}

// VersionEndpoint returns <registry>/v1/packages/<name>/versions/<version>.
func VersionEndpoint(registryURL, name, version string) (string, error) {
	return endpoint(registryURL, "v1", "packages", name, "versions", version)
}

func endpoint(registryURL string, elem ...string) (string, error) {
	base, err := url.Parse(strings.TrimRight(registryURL, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", fmt.Errorf("invalid registry URL %q", registryURL)
	}
	return base.JoinPath(elem...).String(), nil
}

// Dependency is one entry of a published version's dependency set.
type Dependency struct {
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Registry string `json:"registry,omitempty"`
}

// VersionMeta is the registry's metadata for one published version.
type VersionMeta struct {
	Name         string                `json:"name"`
	Version      string                `json:"version"`
	SHA256       string                `json:"sha256"`
	Dependencies map[string]Dependency `json:"dependencies"`
}

// GetVersion fetches name@version's metadata, returning an error wrapping
// ErrNotFound if the registry doesn't have it.
func GetVersion(ctx context.Context, registryURL, name, version string) (*VersionMeta, error) {
	// The registry lists a package's versions at <name>/versions; there is no
	// single-version metadata endpoint.
	versions, err := endpoint(registryURL, "v1", "packages", name, "versions")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, versions, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting registry %s: %w", registryURL, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("%s@%s: %w %s", name, version, ErrNotFound, registryURL)
	default:
		return nil, fmt.Errorf("looking up %s@%s in %s: %s", name, version, registryURL, resp.Status)
	}
	var list struct{ Versions []VersionMeta }
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxDownload)).Decode(&list); err != nil {
		return nil, fmt.Errorf("looking up %s@%s: decoding registry response: %w", name, version, err)
	}
	for _, v := range list.Versions {
		if v.Version == version {
			return &v, nil
		}
	}
	return nil, fmt.Errorf("%s@%s: %w %s", name, version, ErrNotFound, registryURL)
}

// Download fetches name@version's tarball and verifies it against the sha256 the
// registry reports. It returns the tarball and its hex sha256.
func Download(ctx context.Context, registryURL, name, version string) ([]byte, string, error) {
	endpoint, err := VersionEndpoint(registryURL, name, version)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("contacting registry %s: %w", registryURL, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, "", fmt.Errorf("%s@%s: %w %s", name, version, ErrNotFound, registryURL)
	default:
		return nil, "", fmt.Errorf("downloading %s@%s from %s: %s", name, version, registryURL, resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, "", fmt.Errorf("downloading %s@%s: %w", name, version, err)
	}
	if len(data) > maxDownload {
		return nil, "", fmt.Errorf("downloading %s@%s: package exceeds %d bytes", name, version, maxDownload)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if want := resp.Header.Get("X-PSR-SHA256"); want != "" && want != got {
		return nil, "", fmt.Errorf("downloading %s@%s: checksum mismatch (registry says %s, got %s)", name, version, want, got)
	}
	return data, got, nil
}

// ManifestFile is the generated metadata file at the root of every package tarball.
// It describes the package (its dependencies) rather than being an importable file,
// so it is not extracted.
const ManifestFile = "psr.json"

// Extract unpacks a package tarball's .proto files into destDir, accepting only
// regular files at clean relative paths so a malicious tarball can't write outside
// destDir. The root psr.json is skipped.
func Extract(tarball []byte, destDir string) error {
	gz, err := gzip.NewReader(bytes.NewReader(tarball))
	if err != nil {
		return fmt.Errorf("package is not a gzipped tarball: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading tarball: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir || (hdr.Typeflag == tar.TypeReg && hdr.Name == ManifestFile) {
			continue
		}
		n := hdr.Name
		if hdr.Typeflag != tar.TypeReg || path.Ext(n) != ".proto" || n != path.Clean(n) ||
			path.IsAbs(n) || n == ".." || strings.HasPrefix(n, "../") || strings.Contains(n, `\`) {
			return fmt.Errorf("tarball entry %q: only .proto files at clean relative paths are allowed", n)
		}
		dest := filepath.Join(destDir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, io.LimitReader(tr, hdr.Size))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
}

// ErrorMessage extracts the registry's {"error": "..."} message from a response body.
func ErrorMessage(body []byte) string {
	var e struct{ Error string }
	if json.Unmarshal(body, &e) == nil {
		return e.Error
	}
	return ""
}
