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
	"sort"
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

	// Package names can't contain a "versions" segment (storage.ValidateName), so the
	// FIRST "/versions/" separates the name from what follows. File paths after it may
	// contain "versions" directories, which is why this must not be LastIndex.
	i := strings.Index(rest, "/versions/")
	if i < 0 {
		// /v1/packages/<name>/versions
		if name, ok := strings.CutSuffix(rest, "/versions"); ok {
			if !allowMethods(w, r, http.MethodGet) {
				return
			}
			s.listVersions(w, name)
			return
		}
		writeError(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	name := rest[:i]
	version, tail, _ := strings.Cut(rest[i+len("/versions/"):], "/")

	switch {
	case tail == "" && !strings.HasSuffix(r.URL.Path, "/"):
		// /v1/packages/<name>/versions/<version>
		switch r.Method {
		case http.MethodGet:
			s.download(w, name, version)
		case http.MethodPut:
			s.publish(w, r, name, version)
		default:
			allowMethods(w, r, http.MethodGet, http.MethodPut)
		}
	case tail == "files":
		// /v1/packages/<name>/versions/<version>/files
		if allowMethods(w, r, http.MethodGet) {
			s.listFiles(w, name, version)
		}
	case strings.HasPrefix(tail, "files/"):
		// /v1/packages/<name>/versions/<version>/files/<path>
		if allowMethods(w, r, http.MethodGet) {
			s.getFile(w, name, version, strings.TrimPrefix(tail, "files/"))
		}
	default:
		writeError(w, http.StatusNotFound, errors.New("not found"))
	}
}

// allowMethods reports whether r uses one of methods, writing a 405 if it doesn't.
func allowMethods(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, m := range methods {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	return false
}

// FileEntry is one file in a published package version.
type FileEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (s *Server) loadVersion(w http.ResponseWriter, name, version string) ([]byte, bool) {
	data, _, err := s.store.Get(name, version)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s@%s not found", name, version))
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return nil, false
	}
	return data, true
}

func (s *Server) listFiles(w http.ResponseWriter, name, version string) {
	data, ok := s.loadVersion(w, name, version)
	if !ok {
		return
	}
	files := []FileEntry{}
	err := walkTarball(data, func(hdr *tar.Header, _ io.Reader) (bool, error) {
		files = append(files, FileEntry{Path: hdr.Name, Size: hdr.Size})
		return false, nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "version": version, "files": files})
}

func (s *Server) getFile(w http.ResponseWriter, name, version, filePath string) {
	data, ok := s.loadVersion(w, name, version)
	if !ok {
		return
	}
	var content []byte
	found := false
	err := walkTarball(data, func(hdr *tar.Header, r io.Reader) (bool, error) {
		if hdr.Name != filePath {
			return false, nil
		}
		found = true
		b, err := io.ReadAll(r)
		content = b
		return true, err
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s@%s has no file %q", name, version, filePath))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(content)
}

// walkTarball calls fn for each .proto file in a stored package tarball until fn
// returns true. psr.json is skipped: its content is served as version metadata.
// Stored tarballs were checked by ValidateTarball on upload.
func walkTarball(data []byte, fn func(*tar.Header, io.Reader) (bool, error)) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("reading stored package: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading stored package: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg || hdr.Name == ManifestFile {
			continue
		}
		done, err := fn(hdr, tr)
		if err != nil || done {
			return err
		}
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

// TarballFilename is the download name for a version's tarball: slashes in the
// package name become underscores, e.g. acme/greeting 0.1.0 → acme_greeting_0.1.0.tar.gz.
func TarballFilename(name, version string) string {
	return strings.ReplaceAll(name, "/", "_") + "_" + version + ".tar.gz"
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
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", TarballFilename(name, version)))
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
	manifest, err := ValidateTarball(body, name, version)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rel := storage.Release{Description: r.Header.Get("X-PSR-Description"), Dependencies: manifest.Dependencies}
	meta, err := s.store.Put(name, version, rel, body)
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

// ValidateTarball checks an upload is a gzipped tar containing a valid psr.json for
// name@version at its root plus at least one .proto file, with every entry a regular
// file at a clean relative path. It returns the parsed psr.json.
func ValidateTarball(data []byte, name, version string) (*PackageManifest, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("package must be a gzipped tarball: %w", err)
	}
	tr := tar.NewReader(gz)
	var (
		total    int64
		protos   int
		manifest *PackageManifest
	)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading tarball: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("tarball entry %q: only regular files are allowed", hdr.Name)
		}
		n := hdr.Name
		if n != path.Clean(n) || path.IsAbs(n) || n == ".." || strings.HasPrefix(n, "../") || strings.Contains(n, `\`) {
			return nil, fmt.Errorf("tarball entry %q: must be a clean relative path", n)
		}
		total += hdr.Size
		if total > maxUnpackedSize {
			return nil, fmt.Errorf("unpacked package exceeds %d bytes", maxUnpackedSize)
		}
		switch {
		case n == ManifestFile:
			if manifest != nil {
				return nil, fmt.Errorf("tarball contains more than one %s", ManifestFile)
			}
			if hdr.Size > maxManifestSize {
				return nil, fmt.Errorf("%s exceeds %d bytes", ManifestFile, maxManifestSize)
			}
			raw, err := io.ReadAll(io.LimitReader(tr, maxManifestSize))
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", ManifestFile, err)
			}
			if manifest, err = parseManifest(raw, name, version); err != nil {
				return nil, err
			}
		case path.Ext(n) == ".proto":
			protos++
		default:
			return nil, fmt.Errorf("tarball entry %q: only .proto files and a root %s are allowed", n, ManifestFile)
		}
	}
	if protos == 0 {
		return nil, errors.New("package contains no .proto files")
	}
	if manifest == nil {
		return nil, fmt.Errorf("package has no %s; publish it with an up-to-date psr CLI", ManifestFile)
	}
	return manifest, nil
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
