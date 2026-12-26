package publish

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/registryclient"
)

// fakeRegistry serves the read endpoints psr publish uses for name@version packages
// built from files, and answers PUTs with putStatus.
type fakeRegistry struct {
	*httptest.Server
	versions  map[string][]registryclient.VersionMeta // by package name
	tarballs  map[string][]byte                       // by name@version
	putStatus int
}

func newFakeRegistry(t *testing.T) *fakeRegistry {
	t.Helper()
	f := &fakeRegistry{versions: map[string][]registryclient.VersionMeta{}, tarballs: map[string][]byte{}, putStatus: http.StatusCreated}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/v1/packages/")
		if name, ok := strings.CutSuffix(rest, "/versions"); ok && r.Method == http.MethodGet {
			if vs, ok := f.versions[name]; ok {
				json.NewEncoder(w).Encode(map[string]any{"name": name, "versions": vs})
				return
			}
		}
		if name, version, ok := strings.Cut(rest, "/versions/"); ok {
			switch r.Method {
			case http.MethodPut:
				w.WriteHeader(f.putStatus)
				w.Write([]byte(`{"name":"x","version":"y","sha256":"z","size":1}`))
				return
			case http.MethodGet:
				if tb, ok := f.tarballs[name+"@"+version]; ok {
					w.Write(tb)
					return
				}
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

// add publishes name@version with files and deps to the fake registry, returning its sha256.
func (f *fakeRegistry) add(t *testing.T, name, version string, files map[string]string, deps map[string]registryclient.Dependency) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for p, body := range files {
		tw.WriteHeader(&tar.Header{Name: p, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	sum := sha256.Sum256(buf.Bytes())
	hexSum := hex.EncodeToString(sum[:])
	if deps == nil {
		deps = map[string]registryclient.Dependency{}
	}
	f.versions[name] = append(f.versions[name], registryclient.VersionMeta{Name: name, Version: version, SHA256: hexSum, Dependencies: deps})
	f.tarballs[name+"@"+version] = buf.Bytes()
	return hexSum
}

func withDeps(t *testing.T, deps map[string]manifest.Dependency) *manifest.Manifest {
	m := testManifest(t)
	m.Dependencies = deps
	return m
}

func TestResolveDependencies(t *testing.T) {
	reg := newFakeRegistry(t)
	other := newFakeRegistry(t)
	greetingSum := reg.add(t, "acme/greeting", "0.1.0", map[string]string{"acme/greeting/v1/greeting.proto": "greeting"}, nil)
	commonSum := reg.add(t, "acme/common", "1.0.0", map[string]string{"acme/common/v1/common.proto": "common"}, nil)
	typesSum := other.add(t, "other/types", "0.3.0", map[string]string{"other/types.proto": "types"}, nil)

	m := withDeps(t, map[string]manifest.Dependency{
		"acme/greeting": {Version: "0.1.0"},
		"acme/common":   {Path: "../common", Version: "1.0.0"},
		"other/types":   {Version: "0.3.0", Registry: other.URL},
	})
	writeFile(t, filepath.Join(m.Dir, "..", "common", "acme", "common", "v1", "common.proto"), "common")

	deps, warnings, err := ResolveDependencies(context.Background(), m, reg.URL)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]registryclient.Dependency{
		"acme/greeting": {Version: "0.1.0", SHA256: greetingSum},
		"acme/common":   {Version: "1.0.0", SHA256: commonSum},
		"other/types":   {Version: "0.3.0", SHA256: typesSum, Registry: other.URL},
	}
	if len(deps) != len(want) {
		t.Fatalf("deps = %+v, want %+v", deps, want)
	}
	for n, d := range want {
		if deps[n] != d {
			t.Errorf("deps[%s] = %+v, want %+v", n, deps[n], d)
		}
	}
	if len(warnings) != 0 {
		t.Errorf("matching path dependency should not warn, got %v", warnings)
	}
}

func TestResolveDependenciesPathDrift(t *testing.T) {
	reg := newFakeRegistry(t)
	reg.add(t, "acme/common", "1.0.0", map[string]string{"a.proto": "a", "b.proto": "b", "c.proto": "c"}, nil)
	m := withDeps(t, map[string]manifest.Dependency{"acme/common": {Path: "../common", Version: "1.0.0"}})
	local := filepath.Join(m.Dir, "..", "common")
	writeFile(t, filepath.Join(local, "a.proto"), "a")        // same
	writeFile(t, filepath.Join(local, "b.proto"), "b edited") // changed
	writeFile(t, filepath.Join(local, "d.proto"), "d")        // only local; c.proto only published

	deps, warnings, err := ResolveDependencies(context.Background(), m, reg.URL)
	if err != nil {
		t.Fatalf("drift must warn, not fail: %v", err)
	}
	if deps["acme/common"].Version != "1.0.0" {
		t.Errorf("deps = %+v", deps)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "1 changed, 1 only local, 1 only published .proto files") {
		t.Fatalf("warnings = %v", warnings)
	}

	// A single difference reads in the singular.
	writeFile(t, filepath.Join(local, "b.proto"), "b")
	writeFile(t, filepath.Join(local, "c.proto"), "c")
	writeFile(t, filepath.Join(local, "d.proto"), "d edited")
	reg.add(t, "acme/common", "1.0.1", map[string]string{"a.proto": "a", "b.proto": "b", "c.proto": "c", "d.proto": "d"}, nil)
	m.Dependencies["acme/common"] = manifest.Dependency{Path: "../common", Version: "1.0.1"}
	_, warnings, _ = ResolveDependencies(context.Background(), m, reg.URL)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "(1 changed .proto file)") {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestResolveDependenciesErrors(t *testing.T) {
	reg := newFakeRegistry(t)
	reg.add(t, "acme/greeting", "0.1.0", map[string]string{"g.proto": "g"}, nil)

	cases := map[string]struct {
		dep  manifest.Dependency
		want string
	}{
		"bare path":        {manifest.Dependency{Path: "../greeting"}, "is a path dependency and can't be published"},
		"unpublished":      {manifest.Dependency{Version: "0.2.0"}, "acme/greeting 0.2.0 isn't published to " + reg.URL + "; publish it first"},
		"unpublished+path": {manifest.Dependency{Path: "../greeting", Version: "0.2.0"}, "isn't published"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := withDeps(t, map[string]manifest.Dependency{"acme/greeting": tc.dep})
			_, _, err := ResolveDependencies(context.Background(), m, reg.URL)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestPublishConflictNamesDependencyChange(t *testing.T) {
	reg := newFakeRegistry(t)
	reg.putStatus = http.StatusConflict
	reg.add(t, "acme/greeting", "0.1.0", map[string]string{"g.proto": "g"}, map[string]registryclient.Dependency{
		"acme/common": {Version: "1.0.0", SHA256: "aaa"},
		"acme/old":    {Version: "0.1.0", SHA256: "bbb"},
	})
	m := testManifest(t) // acme/greeting@0.1.0

	local := map[string]registryclient.Dependency{
		"acme/common": {Version: "1.1.0", SHA256: "ccc"},
		"acme/new":    {Version: "2.0.0", SHA256: "ddd"},
	}
	_, err := Publish(context.Background(), reg.URL, m, local, []byte("tgz"))
	if !errors.Is(err, ErrAlreadyPublished) {
		t.Fatalf("expected ErrAlreadyPublished, got %v", err)
	}
	want := "acme/greeting@0.1.0: version already published with acme/common 1.0.0, acme/old 0.1.0; " +
		"dependencies changed (acme/common 1.0.0 → 1.1.0, added acme/new 2.0.0, removed acme/old 0.1.0), bump [package].version in psr.toml"
	if err.Error() != want {
		t.Fatalf("err =\n%v\nwant\n%s", err, want)
	}

	// Same dependencies: the plain message.
	_, err = Publish(context.Background(), reg.URL, m, map[string]registryclient.Dependency{
		"acme/common": {Version: "1.0.0", SHA256: "aaa"},
		"acme/old":    {Version: "0.1.0", SHA256: "bbb"},
	}, []byte("tgz"))
	if err == nil || strings.Contains(err.Error(), "dependencies changed") || !strings.Contains(err.Error(), "bump [package].version") {
		t.Fatalf("unchanged deps: err = %v", err)
	}
}
