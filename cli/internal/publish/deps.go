package publish

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/registryclient"
)

// ResolveDependencies pins every dependency in m to the published version it will be
// recorded as in psr.json, checking each one exists in the registry it resolves from
// (its own registry, otherwise registryURL, the publish target).
//
// Path-only dependencies are rejected: consumers can't resolve a local path. For a
// path dependency that also declares a version, the returned warnings note when the
// local files differ from that published version.
func ResolveDependencies(ctx context.Context, m *manifest.Manifest, registryURL string) (map[string]registryclient.Dependency, []string, error) {
	names := make([]string, 0, len(m.Dependencies))
	for name := range m.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)

	deps := make(map[string]registryclient.Dependency, len(names))
	var warnings []string
	for _, name := range names {
		dep := m.Dependencies[name]
		if dep.Version == "" {
			return nil, nil, fmt.Errorf("dependency %q is a path dependency and can't be published; add the published version it corresponds to, e.g. %q = { path = %q, version = \"1.0.0\" }", name, name, dep.Path)
		}
		from := registryURL
		if dep.Registry != "" {
			from = dep.Registry
		}
		meta, err := registryclient.GetVersion(ctx, from, name, dep.Version)
		if errors.Is(err, registryclient.ErrNotFound) {
			return nil, nil, fmt.Errorf("dependency %s %s isn't published to %s; publish it first", name, dep.Version, from)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("dependency %q: %w", name, err)
		}
		deps[name] = registryclient.Dependency{Version: dep.Version, SHA256: meta.SHA256, Registry: dep.Registry}

		if dep.Path != "" {
			drift, err := pathDrift(ctx, m.DependencyPath(dep), from, name, dep.Version)
			if err != nil {
				return nil, nil, fmt.Errorf("dependency %q: %w", name, err)
			}
			if drift != "" {
				warnings = append(warnings, fmt.Sprintf("dependency %s: local path %s differs from published %s (%s); this package will be published against %s",
					name, dep.Path, dep.Version, drift, dep.Version))
			}
		}
	}
	return deps, warnings, nil
}

// pathDrift compares the .proto files under dir with the published version's,
// returning a summary of the differences, or "" if they match.
func pathDrift(ctx context.Context, dir, registryURL, name, version string) (string, error) {
	local, err := localProtos(dir)
	if err != nil {
		return "", err
	}
	tarball, _, err := registryclient.Download(ctx, registryURL, name, version)
	if err != nil {
		return "", err
	}
	published, err := tarballProtos(tarball)
	if err != nil {
		return "", err
	}

	var changed, added, removed int
	for p, sum := range local {
		pub, ok := published[p]
		switch {
		case !ok:
			added++
		case pub != sum:
			changed++
		}
	}
	for p := range published {
		if _, ok := local[p]; !ok {
			removed++
		}
	}
	var parts []string
	for _, c := range []struct {
		n    int
		verb string
	}{{changed, "changed"}, {added, "only local"}, {removed, "only published"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.verb))
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	noun := " .proto files"
	if changed+added+removed == 1 {
		noun = " .proto file"
	}
	return strings.Join(parts, ", ") + noun, nil
}

type digest [sha256.Size]byte

// localProtos maps each .proto under dir (slash-separated, relative to dir) to its
// sha256, the same files `psr install` copies for a path dependency.
func localProtos(dir string) (map[string]digest, error) {
	files := map[string]digest{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(p) != ".proto" {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = sha256.Sum256(data)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading local path %s: %w", dir, err)
	}
	return files, nil
}

// tarballProtos maps each .proto in a package tarball to its sha256.
func tarballProtos(tarball []byte) (map[string]digest, error) {
	gz, err := gzip.NewReader(bytes.NewReader(tarball))
	if err != nil {
		return nil, fmt.Errorf("reading published package: %w", err)
	}
	tr := tar.NewReader(gz)
	files := map[string]digest{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading published package: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg || filepath.Ext(hdr.Name) != ".proto" {
			continue
		}
		h := sha256.New()
		if _, err := io.Copy(h, tr); err != nil {
			return nil, fmt.Errorf("reading published package: %w", err)
		}
		var d digest
		copy(d[:], h.Sum(nil))
		files[hdr.Name] = d
	}
}

// diffDependencies describes how local differs from published, e.g.
// "acme/greeting 0.1.0 → 0.2.0, added acme/common 1.0.0", or "" if they match.
// Only versions and registries are compared: a version's sha256 is fixed by the
// registry, so the same version always has the same checksum.
func diffDependencies(published, local map[string]registryclient.Dependency) string {
	names := map[string]bool{}
	for n := range published {
		names[n] = true
	}
	for n := range local {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)

	var changes []string
	for _, n := range sorted {
		p, inPub := published[n]
		l, inLocal := local[n]
		switch {
		case !inPub:
			changes = append(changes, fmt.Sprintf("added %s %s", n, l.Version))
		case !inLocal:
			changes = append(changes, fmt.Sprintf("removed %s %s", n, p.Version))
		case p.Version != l.Version:
			changes = append(changes, fmt.Sprintf("%s %s → %s", n, p.Version, l.Version))
		case p.Registry != l.Registry:
			changes = append(changes, fmt.Sprintf("%s registry %s → %s", n, orDefault(p.Registry), orDefault(l.Registry)))
		}
	}
	return strings.Join(changes, ", ")
}

func orDefault(registry string) string {
	if registry == "" {
		return "(same registry)"
	}
	return registry
}

// describeDependencies lists deps as "a 1.0.0, b 2.0.0", or "no dependencies".
func describeDependencies(deps map[string]registryclient.Dependency) string {
	if len(deps) == 0 {
		return "no dependencies"
	}
	names := make([]string, 0, len(deps))
	for n := range deps {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = n + " " + deps[n].Version
	}
	return strings.Join(parts, ", ")
}
