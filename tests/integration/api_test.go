package integration

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

const greetingProto = "syntax = \"proto3\";\n\npackage acme.greeting.v1;\n\nmessage Hello {\n  string name = 1;\n}\n"

func TestHealth(t *testing.T) {
	resp, body := do(t, http.MethodGet, baseURL+"/healthz", nil, nil)
	if resp.StatusCode != http.StatusOK || string(body) != "ok\n" {
		t.Fatalf("GET /healthz = %d %q, want 200 \"ok\\n\"", resp.StatusCode, body)
	}
}

func TestPublishAndRepublish(t *testing.T) {
	name := pkg("greeting")
	tb := tarball(t, name, "0.1.0", nil, file{"acme/greeting/v1/greeting.proto", greetingProto})

	meta := publish(t, name, "0.1.0", "Greeting contract", tb)
	switch {
	case meta.Name != name || meta.Version != "0.1.0":
		t.Errorf("published %s@%s, want %s@0.1.0", meta.Name, meta.Version, name)
	case meta.SHA256 != sha256hex(tb):
		t.Errorf("sha256 = %s, want the uploaded bytes' %s", meta.SHA256, sha256hex(tb))
	case meta.Size != int64(len(tb)):
		t.Errorf("size = %d, want %d", meta.Size, len(tb))
	case meta.Description != "Greeting contract":
		t.Errorf("description = %q", meta.Description)
	case meta.Dependencies == nil || len(meta.Dependencies) != 0:
		t.Errorf("dependencies = %#v, want an empty object", meta.Dependencies)
	case meta.PublishedAt.IsZero():
		t.Error("published_at is missing")
	}

	// Published versions are immutable, even with identical or different content.
	if status, body := put(t, name, "0.1.0", "", tb); status != http.StatusConflict {
		t.Errorf("republish identical = %d, want 409: %s", status, body)
	}
	changed := tarball(t, name, "0.1.0", nil, file{"acme/greeting/v1/greeting.proto", greetingProto + "// edit\n"})
	if status, body := put(t, name, "0.1.0", "", changed); status != http.StatusConflict {
		t.Errorf("republish changed = %d, want 409: %s", status, body)
	}
	if vs := versions(t, name); len(vs) != 1 || vs[0].SHA256 != meta.SHA256 {
		t.Errorf("after republish attempts, versions = %+v, want the original only", vs)
	}
}

func TestListPackagesLatestBySemver(t *testing.T) {
	name := pkg("billing")
	proto := file{"acme/billing/v1/billing.proto", `syntax = "proto3";`}
	publish(t, name, "0.1.0", "first", tarball(t, name, "0.1.0", nil, proto))
	publish(t, name, "0.2.0", "second", tarball(t, name, "0.2.0", nil, proto))
	// A patch to an older line, published last: newest, but not the latest version.
	patch := publish(t, name, "0.1.1", "patch", tarball(t, name, "0.1.1", nil, proto))

	s, ok := summaries(t)[name]
	if !ok {
		t.Fatalf("%s missing from GET /v1/packages", name)
	}
	if s.Latest != "0.2.0" || s.Versions != 3 || s.Description != "second" {
		t.Errorf("summary = %+v, want latest 0.2.0 (description \"second\") with 3 versions", s)
	}
	if !s.PublishedAt.Equal(patch.PublishedAt) {
		t.Errorf("published_at = %v, want the last publish time %v", s.PublishedAt, patch.PublishedAt)
	}

	vs := versions(t, name)
	if got := strings.Join(sortedVersions(vs), ","); got != "0.1.0,0.1.1,0.2.0" {
		t.Errorf("versions = %s", got)
	}
	for _, v := range vs {
		if v.Name != name || v.SHA256 == "" || v.Size == 0 || v.PublishedAt.IsZero() || v.Dependencies == nil {
			t.Errorf("version metadata incomplete: %+v", v)
		}
	}
}

func TestDownload(t *testing.T) {
	name := pkg("download")
	tb := tarball(t, name, "1.0.0", nil, file{"a.proto", `syntax = "proto3";`})
	meta := publish(t, name, "1.0.0", "", tb)

	resp, body := do(t, http.MethodGet, versionURL(name, "1.0.0"), nil, nil)
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, tb) {
		t.Fatalf("download = %d, bytes match = %v", resp.StatusCode, bytes.Equal(body, tb))
	}
	wantFilename := strings.ReplaceAll(name, "/", "_") + "_1.0.0.tar.gz"
	for header, want := range map[string]string{
		"Content-Type":        "application/gzip",
		"X-Psr-Sha256":        meta.SHA256,
		"Content-Disposition": `attachment; filename="` + wantFilename + `"`,
	} {
		if got := resp.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestFiles(t *testing.T) {
	name := pkg("files")
	tb := tarball(t, name, "0.1.0", nil,
		file{"acme/greeting/v1/greeting.proto", greetingProto},
		file{"acme/versions/v1/old.proto", `syntax = "proto3";`}, // a "versions" dir must not confuse routing
		file{"empty.proto", ""},
	)
	publish(t, name, "0.1.0", "", tb)
	base := versionURL(name, "0.1.0")

	var list struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Files   []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"files"`
	}
	getJSON(t, base+"/files", http.StatusOK, &list)
	var got []string
	for _, f := range list.Files {
		got = append(got, f.Path)
		if f.Path == "acme/greeting/v1/greeting.proto" && f.Size != int64(len(greetingProto)) {
			t.Errorf("greeting.proto size = %d, want %d", f.Size, len(greetingProto))
		}
	}
	if want := "acme/greeting/v1/greeting.proto,acme/versions/v1/old.proto,empty.proto"; strings.Join(got, ",") != want {
		t.Errorf("files = %v, want %s (psr.json excluded, sorted)", got, want)
	}
	if list.Name != name || list.Version != "0.1.0" {
		t.Errorf("listing is for %s@%s", list.Name, list.Version)
	}

	for path, want := range map[string]string{
		"acme/greeting/v1/greeting.proto": greetingProto,
		"acme/versions/v1/old.proto":      `syntax = "proto3";`,
		"empty.proto":                     "",
	} {
		resp, body := do(t, http.MethodGet, base+"/files/"+path, nil, nil)
		if resp.StatusCode != http.StatusOK || string(body) != want {
			t.Errorf("GET files/%s = %d %q, want 200 %q", path, resp.StatusCode, body, want)
			continue
		}
		if ct := resp.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
			t.Errorf("files/%s content-type = %q", path, ct)
		}
		if n := resp.Header.Get("X-Content-Type-Options"); n != "nosniff" {
			t.Errorf("files/%s X-Content-Type-Options = %q", path, n)
		}
	}

	// psr.json is served as version metadata, not as a file.
	for _, path := range []string{"acme/missing.proto", "psr.json"} {
		if resp, body := do(t, http.MethodGet, base+"/files/"+path, nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET files/%s = %d, want 404: %s", path, resp.StatusCode, body)
		}
	}
}

func TestDependenciesAreRecorded(t *testing.T) {
	base, consumer := pkg("common"), pkg("consumer")
	baseMeta := publish(t, base, "1.2.0", "", tarball(t, base, "1.2.0", nil, file{"acme/common/v1/common.proto", `syntax = "proto3";`}))

	deps := map[string]Dependency{
		base:          {Version: "1.2.0", SHA256: baseMeta.SHA256},
		"other/types": {Version: "2.0.0", SHA256: strings.Repeat("ab", 32), Registry: "https://psr.example.com"},
	}
	meta := publish(t, consumer, "0.1.0", "", tarball(t, consumer, "0.1.0", deps, file{"acme/consumer/v1/consumer.proto", `syntax = "proto3";`}))
	if len(meta.Dependencies) != 2 || meta.Dependencies[base] != deps[base] || meta.Dependencies["other/types"] != deps["other/types"] {
		t.Errorf("publish response dependencies = %+v, want %+v", meta.Dependencies, deps)
	}

	vs := versions(t, consumer)
	if len(vs) != 1 || len(vs[0].Dependencies) != 2 || vs[0].Dependencies[base] != deps[base] || vs[0].Dependencies["other/types"] != deps["other/types"] {
		t.Errorf("versions dependencies = %+v, want %+v", vs, deps)
	}
}

func TestPublishValidation(t *testing.T) {
	name := pkg("invalid")
	proto := file{"x.proto", `syntax = "proto3";`}
	cases := map[string][]byte{
		"not gzip":               []byte("not a tarball"),
		"no psr.json":            rawTarball(t, proto),
		"psr.json wrong name":    rawTarball(t, file{"psr.json", manifestJSON(t, pkg("other"), "0.1.0", nil)}, proto),
		"psr.json wrong version": rawTarball(t, file{"psr.json", manifestJSON(t, name, "9.9.9", nil)}, proto),
		"no dependencies key":    rawTarball(t, file{"psr.json", `{"name":"` + name + `","version":"0.1.0"}`}, proto),
		"non-proto file":         tarball(t, name, "0.1.0", nil, proto, file{"run.sh", "echo hi"}),
		"no proto files":         tarball(t, name, "0.1.0", nil),
		"traversal":              tarball(t, name, "0.1.0", nil, file{"../escape.proto", "x"}),
		"bad dependency sha":     tarball(t, name, "0.1.0", map[string]Dependency{"acme/x": {Version: "1.0.0", SHA256: "nope"}}, proto),
		"dependency range":       tarball(t, name, "0.1.0", map[string]Dependency{"acme/x": {Version: "^1.0.0", SHA256: strings.Repeat("ab", 32)}}, proto),
	}
	for label, tb := range cases {
		t.Run(label, func(t *testing.T) {
			status, body := put(t, name, "0.1.0", "", tb)
			if status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", status, body)
			}
			if !bytes.Contains(body, []byte(`"error"`)) {
				t.Errorf("400 body should carry an error message, got %s", body)
			}
		})
	}

	t.Run("bad version in URL", func(t *testing.T) {
		if status, body := put(t, name, "latest", "", tarball(t, name, "latest", nil, proto)); status != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", status, body)
		}
	})

	// Nothing rejected may have been stored.
	if _, ok := summaries(t)[name]; ok {
		t.Errorf("%s was stored despite every upload being invalid", name)
	}
	if resp, _ := do(t, http.MethodGet, baseURL+"/v1/packages/"+name+"/versions", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("versions of never-published package = %d, want 404", resp.StatusCode)
	}
}

func TestNotFoundAndMethods(t *testing.T) {
	name := pkg("routes")
	publish(t, name, "0.1.0", "", tarball(t, name, "0.1.0", nil, file{"x.proto", `syntax = "proto3";`}))

	for _, path := range []string{
		"/v1/packages/" + pkg("missing") + "/versions",
		"/v1/packages/" + name + "/versions/9.9.9",
		"/v1/packages/" + name + "/versions/9.9.9/files",
		"/v1/packages/" + name,
		"/v1/nope",
	} {
		if resp, body := do(t, http.MethodGet, baseURL+path, nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404: %s", path, resp.StatusCode, body)
		}
	}

	for _, tc := range []struct{ method, path, allow string }{
		{http.MethodDelete, "/v1/packages/" + name + "/versions/0.1.0", "GET, PUT"},
		{http.MethodPost, "/v1/packages/" + name + "/versions", "GET"},
		{http.MethodPut, "/v1/packages/" + name + "/versions/0.1.0/files", "GET"},
		{http.MethodPut, "/v1/packages/" + name + "/versions/0.1.0/files/x.proto", "GET"},
	} {
		resp, body := do(t, tc.method, baseURL+tc.path, nil, nil)
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != tc.allow {
			t.Errorf("%s %s = %d Allow=%q, want 405 Allow=%q: %s", tc.method, tc.path, resp.StatusCode, resp.Header.Get("Allow"), tc.allow, body)
		}
	}

	// The disallowed DELETE didn't remove anything.
	if vs := versions(t, name); len(vs) != 1 {
		t.Errorf("versions after DELETE = %+v", vs)
	}
}
