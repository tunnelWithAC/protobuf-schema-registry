package manifest

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type Manifest struct {
	Dir          string
	Package      PackageConfig
	Dependencies map[string]Dependency
	Generate     []GenerateTarget
}

type PackageConfig struct {
	Name        string
	Version     string
	Description string
	ProtoDir    string `toml:"proto_dir"`
}

// Dependency is a registry dependency pinned to an exact version
// ({ version = "1.2.3" }, optionally with registry = "<url>" to override the default
// registry), a local path dependency ({ path = "..." }), or both
// ({ path = "...", version = "1.2.3" }). With both, local installs and builds use
// the path while `psr publish` records the version, Cargo-style. A path-only
// dependency can be built locally but not published.
type Dependency struct {
	Path     string
	Version  string
	Registry string
}

// IsRegistry reports whether install fetches the dependency from a registry rather
// than copying it from a local path.
func (d Dependency) IsRegistry() bool {
	return d.Path == ""
}

var exactVersionRe = regexp.MustCompile(`^\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$`)

type GenerateTarget struct {
	Language string
	Out      string
	Plugins  []string
	Options  map[string]string
}

// Load reads and validates a psr.toml manifest at path.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest %s: %w", path, err)
	}

	var m Manifest
	md, err := toml.Decode(string(data), &m)
	if err != nil {
		return nil, fmt.Errorf("parsing manifest %s: %w", path, err)
	}
	if err := checkUndecodedKeys(md); err != nil {
		return nil, fmt.Errorf("parsing manifest %s: %w", path, err)
	}

	m.Dir = filepath.Dir(path)
	if m.Package.ProtoDir == "" {
		m.Package.ProtoDir = "proto"
	}

	if err := m.validate(); err != nil {
		return nil, err
	}

	return &m, nil
}

// checkUndecodedKeys rejects any TOML key that BurntSushi's decoder left undecoded
// (i.e. doesn't map to a Manifest struct field) unless it falls under an explicit
// allowlist. This catches typo'd keys (e.g. "protodir" instead of "proto_dir") that
// would otherwise be silently ignored, while still permitting the [toolchain] table
// (parsed-but-ignored per the v1 spec).
func checkUndecodedKeys(md toml.MetaData) error {
	for _, key := range md.Undecoded() {
		k := key.String()
		if k == "toolchain" || strings.HasPrefix(k, "toolchain.") {
			continue
		}
		return fmt.Errorf("unknown key %q", k)
	}
	return nil
}

func (m *Manifest) validate() error {
	for name, dep := range m.Dependencies {
		if name != path.Clean(name) || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, `\`) {
			return fmt.Errorf("dependency %q: name must be a clean relative path (no \"..\", no absolute paths)", name)
		}
		switch {
		case dep.Registry != "" && dep.Version == "":
			return fmt.Errorf("dependency %q: \"registry\" requires \"version\"", name)
		case dep.Path == "" && dep.Version == "":
			return fmt.Errorf("dependency %q: missing required \"path\" or \"version\" field", name)
		case dep.Version != "" && !exactVersionRe.MatchString(dep.Version):
			return fmt.Errorf("dependency %q: version %q must be an exact MAJOR.MINOR.PATCH version (ranges aren't supported yet)", name, dep.Version)
		case dep.Registry != "":
			if u, err := url.Parse(dep.Registry); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("dependency %q: registry %q must be an http(s) URL", name, dep.Registry)
			}
		}
	}

	for i, g := range m.Generate {
		if g.Out == "" {
			return fmt.Errorf("generate[%d]: missing required \"out\" field", i)
		}
		if filepath.IsAbs(g.Out) || !filepath.IsLocal(g.Out) || filepath.Clean(g.Out) == "." {
			return fmt.Errorf("generate[%d]: out %q must be a relative path inside the package directory, not the package directory itself", i, g.Out)
		}
	}

	return nil
}

// ProtoDir returns the absolute path to this package's own .proto sources.
func (m *Manifest) ProtoDir() string {
	return filepath.Join(m.Dir, m.Package.ProtoDir)
}

// DependencyPath returns the absolute path a dependency's declared path resolves to,
// relative to the manifest's own directory.
func (m *Manifest) DependencyPath(dep Dependency) string {
	if filepath.IsAbs(dep.Path) {
		return dep.Path
	}
	return filepath.Join(m.Dir, dep.Path)
}
