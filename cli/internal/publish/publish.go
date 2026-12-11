package publish

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
)

// ErrAlreadyPublished is returned when the registry already has this name@version.
var ErrAlreadyPublished = errors.New("version already published")

// Result is the registry's metadata for a newly published version.
type Result struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

// Pack bundles every .proto file under the manifest's proto_dir into a gzipped
// tarball, with paths relative to proto_dir so they match import paths.
func Pack(m *manifest.Manifest) ([]byte, error) {
	root := m.ProtoDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	count := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || filepath.Ext(p) != ".proto" {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		hdr := &tar.Header{
			Name:     filepath.ToSlash(rel),
			Mode:     0o644,
			Size:     int64(len(data)),
			ModTime:  time.Unix(0, 0), // deterministic tarballs for identical sources
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
		count++
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("packing %s: %w", root, err)
	}
	if count == 0 {
		return nil, fmt.Errorf("no .proto files found under %s", root)
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Publish uploads tarball as m's package name@version to the registry at registryURL.
func Publish(ctx context.Context, registryURL string, m *manifest.Manifest, tarball []byte) (*Result, error) {
	if m.Package.Name == "" || m.Package.Version == "" {
		return nil, errors.New("publishing requires [package] name and version in psr.toml")
	}
	base, err := url.Parse(strings.TrimRight(registryURL, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("invalid registry URL %q", registryURL)
	}
	endpoint := base.JoinPath("v1", "packages", m.Package.Name, "versions", m.Package.Version)

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint.String(), bytes.NewReader(tarball))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/gzip")
	if m.Package.Description != "" {
		req.Header.Set("X-PSR-Description", m.Package.Description)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting registry %s: %w", registryURL, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	switch {
	case resp.StatusCode == http.StatusCreated:
		var r Result
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, fmt.Errorf("decoding registry response: %w", err)
		}
		return &r, nil
	case resp.StatusCode == http.StatusConflict:
		return nil, fmt.Errorf("%s@%s: %w (bump package.version in psr.toml)", m.Package.Name, m.Package.Version, ErrAlreadyPublished)
	default:
		var e struct{ Error string }
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return nil, fmt.Errorf("registry rejected publish (%s): %s", resp.Status, e.Error)
		}
		return nil, fmt.Errorf("registry rejected publish: %s", resp.Status)
	}
}
