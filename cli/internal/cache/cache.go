package cache

import (
	"fmt"
	"os"
	"path/filepath"
)

const envCacheDir = "PSR_CACHE_DIR"

// Root returns the root directory for psr's local package cache, honoring
// PSR_CACHE_DIR if set, else defaulting to os.UserCacheDir()/psr/packages.
func Root() (string, error) {
	if dir := os.Getenv(envCacheDir); dir != "" {
		return dir, nil
	}
	userCache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("determining user cache dir: %w", err)
	}
	return filepath.Join(userCache, "psr", "packages"), nil
}

// PackageDir returns the cache directory a local path dependency named name
// should be resolved into, given the cache root.
func PackageDir(root, name string) string {
	return filepath.Join(root, name, "local")
}

// VersionDir returns the cache directory for a registry dependency pinned to
// version. Registry versions are immutable, so a complete entry is reused as-is.
func VersionDir(root, name, version string) string {
	return filepath.Join(root, name, version)
}
