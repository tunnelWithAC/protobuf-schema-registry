package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tunnelWithAC/protobuf-schema-registry/registry/internal/storage"
)

type entry struct {
	name string
	body string
	typ  byte
}

func makeTarball(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: typ}
		if typ != tar.TypeReg {
			hdr.Size = 0
			hdr.Linkname = "target.proto"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := storage.NewFSStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(store))
	t.Cleanup(srv.Close)
	return srv
}

func put(t *testing.T, url string, body []byte) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	req.Header.Set("X-PSR-Description", "demo package")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestPublishListDownloadRoundTrip(t *testing.T) {
	srv := newServer(t)
	tarball := makeTarball(t, entry{name: "acme/greeting/v1/greeting.proto", body: `syntax = "proto3";`})
	url := srv.URL + "/v1/packages/acme/greeting/versions/0.1.0"

	resp := put(t, url, tarball)
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("publish status = %d: %s", resp.StatusCode, b)
	}
	var meta storage.Meta
	json.NewDecoder(resp.Body).Decode(&meta)
	if meta.Name != "acme/greeting" || meta.Version != "0.1.0" || meta.Description != "demo package" {
		t.Fatalf("unexpected meta %+v", meta)
	}

	if resp := put(t, url, tarball); resp.StatusCode != http.StatusConflict {
		t.Fatalf("republish status = %d, want 409", resp.StatusCode)
	}

	resp, _ = http.Get(srv.URL + "/v1/packages")
	var list struct{ Packages []PackageSummary }
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list.Packages) != 1 || list.Packages[0].Name != "acme/greeting" || list.Packages[0].Latest != "0.1.0" {
		t.Fatalf("list = %+v", list)
	}

	resp, _ = http.Get(srv.URL + "/v1/packages/acme/greeting/versions")
	var versions struct{ Versions []storage.Meta }
	json.NewDecoder(resp.Body).Decode(&versions)
	resp.Body.Close()
	if len(versions.Versions) != 1 || versions.Versions[0].Version != "0.1.0" {
		t.Fatalf("versions = %+v", versions)
	}

	resp, _ = http.Get(url)
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, tarball) {
		t.Fatalf("download status=%d, bytes match=%v", resp.StatusCode, bytes.Equal(got, tarball))
	}
	if resp.Header.Get("X-PSR-SHA256") != meta.SHA256 {
		t.Fatalf("sha header mismatch")
	}
	if got, want := resp.Header.Get("Content-Disposition"), `attachment; filename="acme_greeting_0.1.0.tar.gz"`; got != want {
		t.Fatalf("Content-Disposition = %q, want %q", got, want)
	}
}

func TestPublishRejectsBadInput(t *testing.T) {
	srv := newServer(t)
	cases := map[string]struct {
		path string
		body []byte
		want int
	}{
		"not gzip":       {"/v1/packages/acme/x/versions/0.1.0", []byte("nope"), http.StatusBadRequest},
		"non-proto file": {"/v1/packages/acme/x/versions/0.1.0", makeTarball(t, entry{name: "evil.sh", body: "rm -rf"}), http.StatusBadRequest},
		"traversal":      {"/v1/packages/acme/x/versions/0.1.0", makeTarball(t, entry{name: "../x.proto", body: "x"}), http.StatusBadRequest},
		"symlink":        {"/v1/packages/acme/x/versions/0.1.0", makeTarball(t, entry{name: "x.proto", typ: tar.TypeSymlink}), http.StatusBadRequest},
		"empty":          {"/v1/packages/acme/x/versions/0.1.0", makeTarball(t), http.StatusBadRequest},
		"bad version":    {"/v1/packages/acme/x/versions/latest", makeTarball(t, entry{name: "x.proto", body: "x"}), http.StatusBadRequest},
		"bad name":       {"/v1/packages/acme/1.0.0/versions/0.1.0", makeTarball(t, entry{name: "x.proto", body: "x"}), http.StatusBadRequest},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodPut, srv.URL+tc.path, bytes.NewReader(tc.body))
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}

	resp, _ := http.Get(srv.URL + "/v1/packages")
	var list struct{ Packages []PackageSummary }
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list.Packages) != 0 {
		t.Fatalf("bad uploads were stored: %v", list.Packages)
	}
}

func TestNotFoundRoutes(t *testing.T) {
	srv := newServer(t)
	for _, p := range []string{"/v1/packages/acme/missing/versions", "/v1/packages/acme/missing/versions/0.1.0", "/v1/packages/acme"} {
		resp, _ := http.Get(srv.URL + p)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, resp.StatusCode)
		}
	}
}

func TestListPackagesSummaries(t *testing.T) {
	srv := newServer(t)
	tarball := makeTarball(t, entry{name: "x.proto", body: `syntax = "proto3";`})
	publish := func(name, version, desc string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/v1/packages/"+name+"/versions/"+version, bytes.NewReader(tarball))
		req.Header.Set("X-PSR-Description", desc)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("publish %s@%s = %d", name, version, resp.StatusCode)
		}
	}
	publish("acme/greeting", "0.1.0", "first")
	publish("acme/greeting", "0.2.0", "second")
	publish("acme/greeting", "0.1.1", "patch") // published last, but not the latest version
	publish("acme/billing", "1.0.0", "billing")

	resp, err := http.Get(srv.URL + "/v1/packages")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list struct{ Packages []PackageSummary }
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	if len(list.Packages) != 2 {
		t.Fatalf("got %d packages, want 2: %+v", len(list.Packages), list.Packages)
	}
	billing, greeting := list.Packages[0], list.Packages[1]
	if billing.Name != "acme/billing" || billing.Latest != "1.0.0" || billing.Versions != 1 {
		t.Errorf("billing = %+v", billing)
	}
	if greeting.Name != "acme/greeting" || greeting.Latest != "0.2.0" || greeting.Versions != 3 || greeting.Description != "second" {
		t.Errorf("greeting = %+v", greeting)
	}

	resp, _ = http.Get(srv.URL + "/v1/packages/acme/greeting/versions")
	var versions struct{ Versions []storage.Meta }
	json.NewDecoder(resp.Body).Decode(&versions)
	resp.Body.Close()
	if newest := versions.Versions[len(versions.Versions)-1]; newest.Version != "0.1.1" || !greeting.PublishedAt.Equal(newest.PublishedAt) {
		t.Errorf("published_at = %v, want the 0.1.1 publish time %v", greeting.PublishedAt, newest.PublishedAt)
	}
}

func TestListPackagesEmpty(t *testing.T) {
	srv := newServer(t)
	resp, _ := http.Get(srv.URL + "/v1/packages")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Contains(body, []byte(`"packages": []`)) {
		t.Fatalf("empty registry should return an empty array, got %s", body)
	}
}

func TestFilesEndpoints(t *testing.T) {
	srv := newServer(t)
	greeting := `syntax = "proto3";` + "\npackage acme.greeting.v1;\n"
	tarball := makeTarball(t,
		entry{name: "acme/greeting/v1/greeting.proto", body: greeting},
		// a directory named "versions" must not confuse routing
		entry{name: "acme/versions/v1.proto", body: "syntax = \"proto3\";"},
		entry{name: "empty.proto", body: ""},
	)
	if resp := put(t, srv.URL+"/v1/packages/acme/greeting/versions/0.1.0", tarball); resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish = %d", resp.StatusCode)
	}
	base := srv.URL + "/v1/packages/acme/greeting/versions/0.1.0"

	resp, err := http.Get(base + "/files")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Name, Version string
		Files         []FileEntry
	}
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	want := []FileEntry{
		{Path: "acme/greeting/v1/greeting.proto", Size: int64(len(greeting))},
		{Path: "acme/versions/v1.proto", Size: 18},
		{Path: "empty.proto", Size: 0},
	}
	if resp.StatusCode != http.StatusOK || list.Name != "acme/greeting" || list.Version != "0.1.0" || len(list.Files) != len(want) {
		t.Fatalf("files = %d %+v", resp.StatusCode, list)
	}
	for i := range want {
		if list.Files[i] != want[i] {
			t.Errorf("files[%d] = %+v, want %+v", i, list.Files[i], want[i])
		}
	}

	cases := []struct {
		path, body string
		status     int
	}{
		{"/files/acme/greeting/v1/greeting.proto", greeting, http.StatusOK},
		{"/files/acme/versions/v1.proto", `syntax = "proto3";`, http.StatusOK},
		{"/files/empty.proto", "", http.StatusOK},
		{"/files/acme/missing.proto", "", http.StatusNotFound},
		{"/files/", "", http.StatusNotFound},
		{"/other", "", http.StatusNotFound},
	}
	for _, tc := range cases {
		resp, err := http.Get(base + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Errorf("GET %s = %d, want %d (%s)", tc.path, resp.StatusCode, tc.status, body)
			continue
		}
		if tc.status == http.StatusOK {
			if string(body) != tc.body {
				t.Errorf("GET %s body = %q, want %q", tc.path, body, tc.body)
			}
			if ct := resp.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
				t.Errorf("GET %s content-type = %q", tc.path, ct)
			}
		}
	}

	// the tarball download still works alongside the file routes
	resp, _ = http.Get(base)
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, tarball) {
		t.Errorf("tarball download = %d", resp.StatusCode)
	}

	// unknown versions 404; files are read-only
	if resp, _ := http.Get(srv.URL + "/v1/packages/acme/greeting/versions/9.9.9/files"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("files of unknown version = %d, want 404", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodPut, base+"/files/x.proto", bytes.NewReader(nil))
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "GET" {
		t.Errorf("PUT file = %d allow=%q, want 405 GET", resp.StatusCode, resp.Header.Get("Allow"))
	}
}
