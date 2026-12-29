package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"

	"github.com/tunnelWithAC/protobuf-schema-registry/registry/internal/storage"
)

// ManifestFile is the generated metadata file `psr publish` writes at the root of
// every package tarball. Being inside the tarball, it is covered by the version's
// sha256, so a version's dependency set is as immutable as its .proto files.
const ManifestFile = "psr.json"

// maxManifestSize caps psr.json; it only lists dependencies.
const maxManifestSize = 64 << 10

// PackageManifest is the content of psr.json.
type PackageManifest struct {
	Name         string                        `json:"name"`
	Version      string                        `json:"version"`
	Dependencies map[string]storage.Dependency `json:"dependencies"`
}

var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// parseManifest strictly decodes psr.json and checks it describes name@version.
func parseManifest(data []byte, name, version string) (*PackageManifest, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m PackageManifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", ManifestFile, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: unexpected data after the JSON object", ManifestFile)
	}
	if m.Name != name || m.Version != version {
		return nil, fmt.Errorf("%s describes %s@%s, but is being published as %s@%s", ManifestFile, m.Name, m.Version, name, version)
	}
	if m.Dependencies == nil {
		return nil, fmt.Errorf(`%s: "dependencies" is required (use {} when there are none)`, ManifestFile)
	}
	for dep, d := range m.Dependencies {
		if err := storage.ValidateName(dep); err != nil {
			return nil, fmt.Errorf("%s: dependency: %w", ManifestFile, err)
		}
		if dep == name {
			return nil, fmt.Errorf("%s: %s can't depend on itself", ManifestFile, name)
		}
		if err := storage.ValidateVersion(d.Version); err != nil {
			return nil, fmt.Errorf("%s: dependency %q: %w", ManifestFile, dep, err)
		}
		if !sha256Re.MatchString(d.SHA256) {
			return nil, fmt.Errorf("%s: dependency %q: sha256 must be 64 lowercase hex characters", ManifestFile, dep)
		}
		if d.Registry != "" {
			if u, err := url.Parse(d.Registry); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return nil, fmt.Errorf("%s: dependency %q: registry %q must be an http(s) URL", ManifestFile, dep, d.Registry)
			}
		}
	}
	return &m, nil
}
