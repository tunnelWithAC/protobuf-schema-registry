package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/tunnelWithAC/protobuf-schema-registry/registry/internal/storage"
)

// MaxPackageSize caps an uploaded tarball (compressed).
const MaxPackageSize = 10 << 20

// maxUnpackedSize caps the total uncompressed size while validating an upload.
const maxUnpackedSize = 50 << 20

type Server struct {
	store storage.Store
}

func New(store storage.Store) http.Handler {
	s := &Server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /v1/packages", s.listPackages)
	// Package names contain slashes (e.g. "acme/greeting"), and ServeMux's {name...}
	// wildcard can't be followed by further segments, so everything under
	// /v1/packages/ is routed by hand on the literal "/versions" segment.
	mux.HandleFunc("/v1/packages/", s.packageRoutes)
	return logRequests(mux)
}

// PackageSummary is one row of GET /v1/packages: enough to render a package list
// without a request per package. PublishedAt is when any version was last published.
type PackageSummary struct {
	Name        string    `json:"name"`
	Latest      string    `json:"latest"`
	Description string    `json:"description,omitempty"`
	Versions    int       `json:"versions"`
	PublishedAt time.Time `json:"published_at"`
}

func (s *Server) listPackages(w http.ResponseWriter, _ *http.Request) {
	names, err := s.store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	summaries := make([]PackageSummary, 0, len(names))
	for _, name := range names {
		metas, err := s.store.ListVersions(name)
		if errors.Is(err, storage.ErrNotFound) {
			continue // removed between List and ListVersions
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		// "Latest" is the highest version by semver precedence, which can differ from
		// the most recently published one (e.g. a 0.1.1 patch released after 0.2.0).
		latest := metas[0]
		lastPublished := metas[0].PublishedAt
		for _, m := range metas[1:] {
			if compareVersions(m.Version, latest.Version) > 0 {
				latest = m
			}
			if m.PublishedAt.After(lastPublished) {
				lastPublished = m.PublishedAt
			}
		}
		summaries = append(summaries, PackageSummary{
			Name:        name,
			Latest:      latest.Version,
			Description: latest.Description,
			Versions:    len(metas),
			PublishedAt: lastPublished,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": summaries})
}

func (s *Server) packageRoutes(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/packages/")

	// /v1/packages/<name>/versions
	if name, ok := strings.CutSuffix(rest, "/versions"); ok {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		s.listVersions(w, name)
		return
	}

	// /v1/packages/<name>/versions/<version>
	i := strings.LastIndex(rest, "/versions/")
	if i < 0 {
		writeError(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	name, version := rest[:i], rest[i+len("/versions/"):]
	switch r.Method {
	case http.MethodGet:
		s.download(w, name, version)
	case http.MethodPut:
		s.publish(w, r, name, version)
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (s *Server) listVersions(w http.ResponseWriter, name string) {
	metas, err := s.store.ListVersions(name)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("package %q not found", name))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "versions": metas})
}

func (s *Server) download(w http.ResponseWriter, name, version string) {
	data, meta, err := s.store.Get(name, version)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s@%s not found", name, version))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("X-PSR-SHA256", meta.SHA256)
	w.Write(data)
}

func (s *Server) publish(w http.ResponseWriter, r *http.Request, name, version string) {
	if err := storage.ValidateName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := storage.ValidateVersion(version); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPackageSize))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("package exceeds %d bytes", MaxPackageSize))
		return
	}
	if err := ValidateTarball(body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	meta, err := s.store.Put(name, version, r.Header.Get("X-PSR-Description"), body)
	if errors.Is(err, storage.ErrExists) {
		writeError(w, http.StatusConflict, fmt.Errorf("%s@%s is already published; versions are immutable", name, version))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, meta)
}

// ValidateTarball checks an upload is a gzipped tar containing only regular .proto
// files at clean relative paths, and at least one of them.
func ValidateTarball(data []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("package must be a gzipped tarball: %w", err)
	}
	tr := tar.NewReader(gz)
	var total int64
	protos := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tarball: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			return fmt.Errorf("tarball entry %q: only regular files are allowed", hdr.Name)
		}
		n := hdr.Name
		if n != path.Clean(n) || path.IsAbs(n) || n == ".." || strings.HasPrefix(n, "../") || strings.Contains(n, `\`) {
			return fmt.Errorf("tarball entry %q: must be a clean relative path", n)
		}
		if path.Ext(n) != ".proto" {
			return fmt.Errorf("tarball entry %q: only .proto files are allowed", n)
		}
		total += hdr.Size
		if total > maxUnpackedSize {
			return fmt.Errorf("unpacked package exceeds %d bytes", maxUnpackedSize)
		}
		protos++
	}
	if protos == 0 {
		return errors.New("package contains no .proto files")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
