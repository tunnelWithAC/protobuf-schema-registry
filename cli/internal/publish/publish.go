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
	"os"
	"path/filepath"
	"time"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/registryclient"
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

// PackageManifest is the content of psr.json, the generated metadata file at the
// root of every package tarball. Being inside the tarball, it is covered by the
// version's sha256, so a version's dependencies are as immutable as its files.
// It deliberately excludes local-only settings from psr.toml (generate targets,
// proto_dir, dependency paths).
type PackageManifest struct {
	Name         string                               `json:"name"`
	Version      string                               `json:"version"`
	Dependencies map[string]registryclient.Dependency `json:"dependencies"`
}

// EncodeManifest renders psr.json deterministically: encoding/json sorts map keys,
// so the same inputs always produce the same bytes (and the same tarball).
func EncodeManifest(m *manifest.Manifest, deps map[string]registryclient.Dependency) ([]byte, error) {
	if deps == nil {
		deps = map[string]registryclient.Dependency{}
	}
	data, err := json.MarshalIndent(PackageManifest{Name: m.Package.Name, Version: m.Package.Version, Dependencies: deps}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Pack bundles a generated psr.json recording deps, plus every .proto file under the
// manifest's proto_dir (paths relative to proto_dir so they match import paths),
// into a gzipped tarball.
func Pack(m *manifest.Manifest, deps map[string]registryclient.Dependency) ([]byte, error) {
	root := m.ProtoDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	manifestJSON, err := EncodeManifest(m, deps)
	if err != nil {
		return nil, err
	}
	if err := writeEntry(tw, registryclient.ManifestFile, manifestJSON); err != nil {
		return nil, err
	}

	count := 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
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
		if err := writeEntry(tw, filepath.ToSlash(rel), data); err != nil {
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

func writeEntry(tw *tar.Writer, name string, data []byte) error {
	hdr := &tar.Header{
		Name:     name,
		Mode:     0o644,
		Size:     int64(len(data)),
		ModTime:  time.Unix(0, 0), // deterministic tarballs for identical sources
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

// Publish uploads tarball as m's package name@version to the registry at registryURL.
// deps are the dependencies packed into tarball's psr.json; if the version is already
// published, they are compared with the published ones to explain the conflict.
func Publish(ctx context.Context, registryURL string, m *manifest.Manifest, deps map[string]registryclient.Dependency, tarball []byte) (*Result, error) {
	if m.Package.Name == "" || m.Package.Version == "" {
		return nil, errors.New("publishing requires [package] name and version in psr.toml")
	}
	endpoint, err := registryclient.VersionEndpoint(registryURL, m.Package.Name, m.Package.Version)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(tarball))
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
		return nil, conflictError(ctx, registryURL, m, deps)
	default:
		if msg := registryclient.ErrorMessage(body); msg != "" {
			return nil, fmt.Errorf("registry rejected publish (%s): %s", resp.Status, msg)
		}
		return nil, fmt.Errorf("registry rejected publish: %s", resp.Status)
	}
}

// conflictError explains a 409: when the published version's dependencies differ from
// the local ones, it names the change, since a dependency change needs a new version.
func conflictError(ctx context.Context, registryURL string, m *manifest.Manifest, deps map[string]registryclient.Dependency) error {
	ref := m.Package.Name + "@" + m.Package.Version
	published, err := registryclient.GetVersion(ctx, registryURL, m.Package.Name, m.Package.Version)
	if err == nil {
		if diff := diffDependencies(published.Dependencies, deps); diff != "" {
			return fmt.Errorf("%s: %w with %s; dependencies changed (%s), bump [package].version in psr.toml",
				ref, ErrAlreadyPublished, describeDependencies(published.Dependencies), diff)
		}
	}
	return fmt.Errorf("%s: %w (bump [package].version in psr.toml)", ref, ErrAlreadyPublished)
}
