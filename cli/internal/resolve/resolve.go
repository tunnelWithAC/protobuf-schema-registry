package resolve

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/cache"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/registryclient"
)

// Resolved records the cache directory a dependency was resolved into.
type Resolved struct {
	Name    string
	Dir     string
	Version string // empty for path dependencies
	Cached  bool   // true if a registry dependency was served from the cache
}

// Install resolves every dependency declared in m into the cache rooted at cacheRoot.
//
// Path dependencies are re-copied from source on every run rather than trusting
// existing cache contents (self-heal by re-resolution), since local paths are cheap
// to re-copy and have no immutable version to key off.
//
// Registry dependencies ({ version = "..." }) are downloaded from the dependency's
// registry, or registryURL if it doesn't name one. Published versions are immutable,
// so a complete cache entry is reused without contacting the registry, which lets
// builds run offline once everything is cached; an incomplete entry is re-downloaded.
func Install(ctx context.Context, m *manifest.Manifest, cacheRoot, registryURL string) ([]Resolved, error) {
	names := make([]string, 0, len(m.Dependencies))
	for name := range m.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)

	resolved := make([]Resolved, 0, len(names))
	for _, name := range names {
		dep := m.Dependencies[name]
		var (
			r   Resolved
			err error
		)
		if dep.IsRegistry() {
			r, err = installRegistry(ctx, name, dep, cacheRoot, registryURL)
		} else {
			r, err = installPath(m, name, dep, cacheRoot)
		}
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, r)
	}
	return resolved, nil
}

func installPath(m *manifest.Manifest, name string, dep manifest.Dependency, cacheRoot string) (Resolved, error) {
	srcDir := m.DependencyPath(dep)

	info, err := os.Stat(srcDir)
	if err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: path %q: %w", name, srcDir, err)
	}
	if !info.IsDir() {
		return Resolved{}, fmt.Errorf("dependency %q: path %q is not a directory", name, srcDir)
	}

	destDir := cache.PackageDir(cacheRoot, name)
	if err := copyProtoFiles(srcDir, destDir); err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}

	n, err := countProtoFiles(destDir)
	if err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}
	if n == 0 {
		return Resolved{}, fmt.Errorf("dependency %q: path %q contains no .proto files", name, srcDir)
	}

	return Resolved{Name: name, Dir: destDir}, nil
}

// completeMarker is written last into a registry dependency's cache dir; its
// presence means the entry was fully extracted and can be trusted.
const completeMarker = ".psr-sha256"

func installRegistry(ctx context.Context, name string, dep manifest.Dependency, cacheRoot, registryURL string) (Resolved, error) {
	destDir := cache.VersionDir(cacheRoot, name, dep.Version)
	if _, err := os.Stat(filepath.Join(destDir, completeMarker)); err == nil {
		return Resolved{Name: name, Dir: destDir, Version: dep.Version, Cached: true}, nil
	}

	if dep.Registry != "" {
		registryURL = dep.Registry
	}
	tarball, sum, err := registryclient.Download(ctx, registryURL, name, dep.Version)
	if err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}

	// Extract into a staging dir next to the destination and rename it into place,
	// so an interrupted install never leaves a partial entry that looks complete.
	parent := filepath.Dir(destDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: creating cache dir: %w", name, err)
	}
	staging, err := os.MkdirTemp(parent, ".staging-")
	if err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}
	defer os.RemoveAll(staging)

	if err := registryclient.Extract(tarball, staging); err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}
	if err := os.WriteFile(filepath.Join(staging, completeMarker), []byte(sum+"\n"), 0o644); err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}
	if err := os.RemoveAll(destDir); err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: clearing stale cache dir: %w", name, err)
	}
	if err := os.Rename(staging, destDir); err != nil {
		return Resolved{}, fmt.Errorf("dependency %q: %w", name, err)
	}
	return Resolved{Name: name, Dir: destDir, Version: dep.Version}, nil
}

func copyProtoFiles(srcDir, destDir string) error {
	if err := os.RemoveAll(destDir); err != nil {
		return fmt.Errorf("clearing cache dir %q: %w", destDir, err)
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("creating cache dir %q: %w", destDir, err)
	}
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".proto") {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		destPath := filepath.Join(destDir, rel)
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destPath, data, 0o644)
	})
}

func countProtoFiles(dir string) (int, error) {
	count := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".proto") {
			count++
		}
		return nil
	})
	return count, err
}
