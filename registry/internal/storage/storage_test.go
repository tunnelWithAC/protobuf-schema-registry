package storage

import (
	"errors"
	"reflect"
	"testing"
)

func TestPutGetList(t *testing.T) {
	s, err := NewFSStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Put("acme/greeting", "0.1.0", Release{Description: "hello"}, []byte("tar-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("acme/greeting", "0.2.0", Release{}, []byte("tar-2")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("acme", "1.0.0", Release{}, []byte("tar-3")); err != nil {
		t.Fatal(err)
	}

	data, meta, err := s.Get("acme/greeting", "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tar-1" || meta.Description != "hello" || meta.SHA256 == "" || meta.Size != 5 {
		t.Fatalf("unexpected get result: %q %+v", data, meta)
	}

	names, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme", "acme/greeting"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("List() = %v, want %v", names, want)
	}

	versions, err := s.ListVersions("acme/greeting")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].Version != "0.1.0" || versions[1].Version != "0.2.0" {
		t.Fatalf("ListVersions() = %+v", versions)
	}

	// "acme" must not report acme/greeting's directory as one of its versions.
	versions, err = s.ListVersions("acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 || versions[0].Version != "1.0.0" {
		t.Fatalf("ListVersions(acme) = %+v", versions)
	}
}

func TestPutDuplicateIsRejected(t *testing.T) {
	s, _ := NewFSStore(t.TempDir())
	if _, err := s.Put("acme/greeting", "0.1.0", Release{}, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("acme/greeting", "0.1.0", Release{}, []byte("b")); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	data, _, _ := s.Get("acme/greeting", "0.1.0")
	if string(data) != "a" {
		t.Fatalf("original version was overwritten: %q", data)
	}
}

func TestNotFound(t *testing.T) {
	s, _ := NewFSStore(t.TempDir())
	if _, _, err := s.Get("acme/missing", "0.1.0"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get: expected ErrNotFound, got %v", err)
	}
	if _, err := s.ListVersions("acme/missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListVersions: expected ErrNotFound, got %v", err)
	}
	names, err := s.List()
	if err != nil || len(names) != 0 {
		t.Fatalf("List() on empty store = %v, %v", names, err)
	}
}

func TestValidation(t *testing.T) {
	badNames := []string{"", ".", "..", "../x", "/abs", "a//b", "a/./b", `a\b`, "a/versions/b", "acme/1.0.0", ".hidden", "a/"}
	for _, n := range badNames {
		if err := ValidateName(n); err == nil {
			t.Errorf("ValidateName(%q) = nil, want error", n)
		}
	}
	for _, n := range []string{"acme", "acme/greeting", "a/b/c-d_e"} {
		if err := ValidateName(n); err != nil {
			t.Errorf("ValidateName(%q) = %v", n, err)
		}
	}

	for _, v := range []string{"", "1", "1.0", "v1.0.0", "1.0.0/../x", "1.0.0-"} {
		if err := ValidateVersion(v); err == nil {
			t.Errorf("ValidateVersion(%q) = nil, want error", v)
		}
	}
	for _, v := range []string{"0.1.0", "1.2.3-rc.1", "1.2.3+build.5"} {
		if err := ValidateVersion(v); err != nil {
			t.Errorf("ValidateVersion(%q) = %v", v, err)
		}
	}

	s, _ := NewFSStore(t.TempDir())
	if _, err := s.Put("../escape", "0.1.0", Release{}, []byte("x")); err == nil {
		t.Fatal("Put accepted a traversal name")
	}
}

func TestPutStoresDependencies(t *testing.T) {
	s, err := NewFSStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deps := map[string]Dependency{"acme/greeting": {Version: "0.1.0", SHA256: "abc"}}
	if _, err := s.Put("acme/hello", "0.1.0", Release{Dependencies: deps}, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("acme/none", "0.1.0", Release{}, []byte("b")); err != nil {
		t.Fatal(err)
	}

	_, meta, err := s.Get("acme/hello", "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(meta.Dependencies, deps) {
		t.Fatalf("dependencies = %+v, want %+v", meta.Dependencies, deps)
	}
	_, meta, _ = s.Get("acme/none", "0.1.0")
	if meta.Dependencies == nil || len(meta.Dependencies) != 0 {
		t.Fatalf("no dependencies should be stored as an empty map, got %#v", meta.Dependencies)
	}
}
