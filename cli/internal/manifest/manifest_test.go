package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

func writeManifest(t *testing.T, dir, contents string) string {
	t.Helper()
	path := filepath.Join(dir, "psr.toml")
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("writing manifest: %v", err)
	}
	return path
}

func TestLoad_ValidManifest(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
name = "example-service"
version = "0.1.0"
proto_dir = "proto"

[dependencies]
"acme/common" = { path = "../local-proto" }

[[generate]]
language = "go"
out = "gen/go"
plugins = ["go", "go-grpc"]
options = { paths = "source_relative" }
`)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if m.Package.Name != "example-service" {
		t.Errorf("Package.Name = %q, want %q", m.Package.Name, "example-service")
	}
	if m.Package.ProtoDir != "proto" {
		t.Errorf("Package.ProtoDir = %q, want %q", m.Package.ProtoDir, "proto")
	}
	dep, ok := m.Dependencies["acme/common"]
	if !ok {
		t.Fatalf("missing dependency acme/common")
	}
	if dep.Path != "../local-proto" {
		t.Errorf("dep.Path = %q, want %q", dep.Path, "../local-proto")
	}
	if len(m.Generate) != 1 || m.Generate[0].Language != "go" {
		t.Fatalf("Generate = %+v, want one go target", m.Generate)
	}
	if m.Generate[0].Options["paths"] != "source_relative" {
		t.Errorf("Generate[0].Options[paths] = %q, want %q", m.Generate[0].Options["paths"], "source_relative")
	}
}

func TestLoad_DefaultProtoDir(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
name = "example-service"
`)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if m.Package.ProtoDir != "proto" {
		t.Errorf("Package.ProtoDir = %q, want default %q", m.Package.ProtoDir, "proto")
	}
}

func TestLoad_RejectsVersionDependency(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[dependencies]
"acme/common" = "^1.2"
`)

	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error for version dependency")
	}
}

func TestLoad_RejectsMissingPath(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[dependencies]
"acme/common" = {}
`)

	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error for dependency missing path")
	}
}

func TestLoad_MissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "does-not-exist.toml")); err == nil {
		t.Fatal("Load() error = nil, want error for missing file")
	}
}

func TestManifest_ProtoDir(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
proto_dir = "proto"
`)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := filepath.Join(dir, "proto")
	if got := m.ProtoDir(); got != want {
		t.Errorf("ProtoDir() = %q, want %q", got, want)
	}
}

func TestManifest_DependencyPath(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[dependencies]
"acme/common" = { path = "../local-proto" }
`)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := filepath.Join(dir, "../local-proto")
	if got := m.DependencyPath(m.Dependencies["acme/common"]); got != want {
		t.Errorf("DependencyPath() = %q, want %q", got, want)
	}
}

func TestLoad_IgnoresUnknownToolchainTable(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
name = "example-service"

[toolchain]
[toolchain.plugins.go]
enabled = true
`)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if m.Package.Name != "example-service" {
		t.Errorf("Package.Name = %q, want %q", m.Package.Name, "example-service")
	}
}

func TestLoad_RejectsDependencyNameTraversal(t *testing.T) {
	cases := []string{`"../escape"`, `"a/../.."`, `".."`}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeManifest(t, dir, `
[dependencies]
`+name+` = { path = "../local-proto" }
`)
			if _, err := Load(path); err == nil {
				t.Fatalf("Load() error = nil, want error for path-traversal dependency name %s", name)
			}
		})
	}
}

func TestLoad_AcceptsNormalDependencyName(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[dependencies]
"acme/common" = { path = "../local-proto" }
`)
	if _, err := Load(path); err != nil {
		t.Fatalf("Load() error = %v, want nil for normal dependency name", err)
	}
}

func TestLoad_RejectsGenerateOutTraversal(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[[generate]]
language = "go"
out = "../SIBLING"
plugins = ["go"]
`)
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error for out = \"../SIBLING\"")
	}
}

func TestLoad_RejectsGenerateOutEqualToPackageDir(t *testing.T) {
	for _, out := range []string{".", "gen/..", "gen/../."} {
		dir := t.TempDir()
		path := writeManifest(t, dir, `
[[generate]]
language = "go"
out = "`+out+`"
plugins = ["go"]
`)
		if _, err := Load(path); err == nil {
			t.Errorf("Load() error = nil for out = %q, want error (out must not resolve to the package directory itself)", out)
		}
	}
}

func TestLoad_RejectsGenerateOutEmpty(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[[generate]]
language = "go"
plugins = ["go"]
`)
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error for missing out field")
	}
}

func TestLoad_AcceptsNormalGenerateOut(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[[generate]]
language = "go"
out = "gen/go"
plugins = ["go"]
`)
	if _, err := Load(path); err != nil {
		t.Fatalf("Load() error = %v, want nil for out = \"gen/go\"", err)
	}
}

func TestLoad_RejectsUnknownKey(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
name = "example-service"
protodir = "proto"
`)
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error for typo'd key \"protodir\"")
	}
}

func TestLoad_AcceptsPackageDescription(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
name = "example-service"
description = "a decorative description"
`)
	if _, err := Load(path); err != nil {
		t.Fatalf("Load() error = %v, want nil for package.description", err)
	}
}

func TestLoad_AcceptsPathAndVersion(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[package]
name = "example-service"

[dependencies]
"acme/common" = { path = "../local-proto", version = "1.0.0" }
"acme/other"  = { path = "../other", version = "2.0.0", registry = "https://registry.example.com" }
`)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	// Local installs use the path; the version is what gets published.
	if dep := m.Dependencies["acme/common"]; dep.IsRegistry() || dep.Path != "../local-proto" || dep.Version != "1.0.0" {
		t.Errorf("acme/common = %+v, want a path dependency that also pins 1.0.0", dep)
	}
}

func TestLoad_RejectsBadPathAndVersion(t *testing.T) {
	cases := map[string]string{
		"partial version":          `"acme/x" = { path = "../x", version = "1.0" }`,
		"registry without version": `"acme/x" = { path = "../x", registry = "https://registry.example.com" }`,
	}
	for name, dep := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeManifest(t, t.TempDir(), "[dependencies]\n"+dep+"\n")
			if _, err := Load(path); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}

func TestLoad_AcceptsRegistryDependency(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, `
[dependencies]
"acme/greeting" = { version = "0.1.0" }
"acme/billing"  = { version = "2.0.0-rc.1", registry = "https://registry.example.com" }
`)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if dep := m.Dependencies["acme/greeting"]; !dep.IsRegistry() || dep.Version != "0.1.0" {
		t.Errorf("acme/greeting = %+v, want registry dep at 0.1.0", dep)
	}
	if dep := m.Dependencies["acme/billing"]; dep.Registry != "https://registry.example.com" {
		t.Errorf("acme/billing registry = %q", dep.Registry)
	}
}

func TestLoad_RejectsBadRegistryDependency(t *testing.T) {
	cases := map[string]string{
		"version range":   `"acme/x" = { version = "^1.2.0" }`,
		"partial version": `"acme/x" = { version = "1.2" }`,
		"registry only":   `"acme/x" = { registry = "http://localhost:8080" }`,
		"bad registry":    `"acme/x" = { version = "1.0.0", registry = "localhost:8080" }`,
	}
	for name, dep := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeManifest(t, t.TempDir(), "[dependencies]\n"+dep+"\n")
			if _, err := Load(path); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}
