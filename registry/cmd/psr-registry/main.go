// Command psr-registry runs a minimal protobuf schema registry backed by the local
// filesystem. It is the server side of `psr publish`.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/tunnelWithAC/protobuf-schema-registry/registry/internal/api"
	"github.com/tunnelWithAC/protobuf-schema-registry/registry/internal/storage"
)

func main() {
	addr := envOr("PSR_REGISTRY_ADDR", ":8080")
	dataDir := envOr("PSR_REGISTRY_DATA_DIR", "/data")

	store, err := storage.NewFSStore(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("psr-registry listening on %s (data dir %s)", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, api.New(store)))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
