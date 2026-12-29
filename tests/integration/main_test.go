// Package integration is a black-box test suite for the registry's HTTP API. It runs
// against a live registry at $PSR_INTEGRATION_URL; `make integration-test` starts a
// throwaway one in Docker, runs the suite and tears it down.
//
// It is a separate module that only speaks HTTP, so it can't depend on registry
// internals. Package names are unique per run, so the suite also works against a
// registry that already has data.
package integration

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

var (
	baseURL string
	// prefix namespaces this run's packages, e.g. "it-1767000000000000000".
	prefix = fmt.Sprintf("it-%d", time.Now().UnixNano())
)

func TestMain(m *testing.M) {
	baseURL = strings.TrimRight(os.Getenv("PSR_INTEGRATION_URL"), "/")
	if baseURL == "" {
		fmt.Println("skipping integration tests: PSR_INTEGRATION_URL is not set (run `make integration-test` from the repo root)")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// pkg returns a run-unique package name, e.g. pkg("greeting") = "it-123/greeting".
func pkg(name string) string {
	return prefix + "/" + name
}
