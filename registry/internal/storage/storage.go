package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	// ErrExists is returned when publishing a name@version that is already stored.
	// Published versions are immutable.
	ErrExists = errors.New("version already published")
	// ErrNotFound is returned when a package or version doesn't exist.
	ErrNotFound = errors.New("not found")
)

// Meta describes one published package version.
type Meta struct {
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	Description string    `json:"description,omitempty"`
	SHA256      string    `json:"sha256"`
	Size        int64     `json:"size"`
	PublishedAt time.Time `json:"published_at"`
	// Dependencies is the version's immutable dependency set, keyed by package name.
	// It is always present ({} when there are none).
	Dependencies map[string]Dependency `json:"dependencies"`
}

// Dependency pins a dependency to the exact published version a package was built
// against. Registry is set only when the dependency comes from a different registry
// than the package itself.
type Dependency struct {
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Registry string `json:"registry,omitempty"`
}

// Release is the publisher-supplied metadata stored alongside a new version.
type Release struct {
	Description  string
	Dependencies map[string]Dependency
}

// Store is the storage backend the API layer depends on. FSStore is the only
// implementation today; S3/database backends are tracked in issue #2.
type Store interface {
	Put(name, version string, rel Release, tarball []byte) (Meta, error)
	Get(name, version string) ([]byte, Meta, error)
	List() ([]string, error)
	ListVersions(name string) ([]Meta, error)
}

const (
	tarballFile = "package.tar.gz"
	metaFile    = "meta.json"
)

var versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$`)

// ValidateName applies the same traversal rules the CLI uses for dependency names:
// a clean relative slash-separated path with no "..", backslashes or empty segments.
func ValidateName(name string) error {
	if name == "" || name != path.Clean(name) || path.IsAbs(name) || name == ".." ||
		strings.HasPrefix(name, "../") || strings.Contains(name, `\`) || name == "." {
		return fmt.Errorf("invalid package name %q: must be a clean relative path like \"acme/greeting\"", name)
	}
	for _, seg := range strings.Split(name, "/") {
		// "versions" is the URL separator, and version-shaped segments would collide
		// with another package's version directories on disk.
		if seg == "" || seg == "." || seg == ".." || seg == "versions" || versionRe.MatchString(seg) || strings.HasPrefix(seg, ".") {
			return fmt.Errorf("invalid package name %q: bad segment %q", name, seg)
		}
	}
	return nil
}

// ValidateVersion requires a semver-shaped version string.
func ValidateVersion(version string) error {
	if !versionRe.MatchString(version) {
		return fmt.Errorf("invalid version %q: must look like MAJOR.MINOR.PATCH", version)
	}
	return nil
}

// FSStore stores packages on the local filesystem under
// <root>/packages/<name>/<version>/{package.tar.gz,meta.json}.
type FSStore struct {
	root string
	mu   sync.Mutex // serialises Put so concurrent publishes of one version can't both win
}

func NewFSStore(root string) (*FSStore, error) {
	if err := os.MkdirAll(filepath.Join(root, "packages"), 0o755); err != nil {
		return nil, fmt.Errorf("creating data dir: %w", err)
	}
	return &FSStore{root: root}, nil
}

func (s *FSStore) pkgDir(name string) string {
	return filepath.Join(s.root, "packages", filepath.FromSlash(name))
}

func (s *FSStore) Put(name, version string, rel Release, tarball []byte) (Meta, error) {
	if err := ValidateName(name); err != nil {
		return Meta{}, err
	}
	if err := ValidateVersion(version); err != nil {
		return Meta{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Join(s.pkgDir(name), version)
	if _, err := os.Stat(dir); err == nil {
		return Meta{}, ErrExists
	}

	deps := rel.Dependencies
	if deps == nil {
		deps = map[string]Dependency{}
	}
	sum := sha256.Sum256(tarball)
	meta := Meta{
		Name:         name,
		Version:      version,
		Description:  rel.Description,
		SHA256:       hex.EncodeToString(sum[:]),
		Size:         int64(len(tarball)),
		PublishedAt:  time.Now().UTC(),
		Dependencies: deps,
	}
	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return Meta{}, err
	}

	// Write into a staging dir and rename into place so a half-written version is
	// never visible to readers.
	if err := os.MkdirAll(s.pkgDir(name), 0o755); err != nil {
		return Meta{}, err
	}
	staging, err := os.MkdirTemp(s.pkgDir(name), ".staging-")
	if err != nil {
		return Meta{}, err
	}
	defer os.RemoveAll(staging)
	if err := os.WriteFile(filepath.Join(staging, tarballFile), tarball, 0o644); err != nil {
		return Meta{}, err
	}
	if err := os.WriteFile(filepath.Join(staging, metaFile), metaJSON, 0o644); err != nil {
		return Meta{}, err
	}
	if err := os.Rename(staging, dir); err != nil {
		return Meta{}, fmt.Errorf("committing %s@%s: %w", name, version, err)
	}
	return meta, nil
}

func (s *FSStore) Get(name, version string) ([]byte, Meta, error) {
	if ValidateName(name) != nil || ValidateVersion(version) != nil {
		return nil, Meta{}, ErrNotFound
	}
	dir := filepath.Join(s.pkgDir(name), version)
	meta, err := readMeta(dir)
	if err != nil {
		return nil, Meta{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, tarballFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Meta{}, ErrNotFound
	}
	return data, meta, err
}

// List returns every package name that has at least one published version.
func (s *FSStore) List() ([]string, error) {
	base := filepath.Join(s.root, "packages")
	var names []string
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".staging-") {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() == metaFile {
			// p = base/<name>/<version>/meta.json
			rel, err := filepath.Rel(base, filepath.Dir(filepath.Dir(p)))
			if err != nil {
				return err
			}
			names = append(names, filepath.ToSlash(rel))
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	names = dedupe(names)
	sort.Strings(names)
	return names, nil
}

func (s *FSStore) ListVersions(name string) ([]Meta, error) {
	if ValidateName(name) != nil {
		return nil, ErrNotFound
	}
	entries, err := os.ReadDir(s.pkgDir(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var metas []Meta
	for _, e := range entries {
		if !e.IsDir() || ValidateVersion(e.Name()) != nil {
			continue
		}
		m, err := readMeta(filepath.Join(s.pkgDir(name), e.Name()))
		if err != nil {
			continue // a sub-package directory, not a version
		}
		metas = append(metas, m)
	}
	if len(metas) == 0 {
		return nil, ErrNotFound
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i].PublishedAt.Before(metas[j].PublishedAt) })
	return metas, nil
}

func readMeta(dir string) (Meta, error) {
	data, err := os.ReadFile(filepath.Join(dir, metaFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Meta{}, ErrNotFound
	}
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, fmt.Errorf("corrupt metadata in %s: %w", dir, err)
	}
	return m, nil
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
