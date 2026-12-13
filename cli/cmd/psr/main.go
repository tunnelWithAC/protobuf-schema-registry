package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/cache"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/codegen"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/manifest"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/publish"
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/resolve"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: psr <install|build|clean|publish>")
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "install":
		err = runInstall()
	case "build":
		err = runBuild()
	case "clean":
		err = runClean()
	case "publish":
		err = runPublish(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "psr: "+err.Error())
		os.Exit(1)
	}
}

func loadManifest() (*manifest.Manifest, error) {
	return manifest.Load("psr.toml")
}

func runInstall() error {
	m, err := loadManifest()
	if err != nil {
		return err
	}
	root, err := cache.Root()
	if err != nil {
		return err
	}
	resolved, err := resolve.Install(m, root)
	if err != nil {
		return err
	}
	for _, r := range resolved {
		fmt.Printf("resolved %s -> %s\n", r.Name, r.Dir)
	}
	return nil
}

func runBuild() error {
	m, err := loadManifest()
	if err != nil {
		return err
	}
	root, err := cache.Root()
	if err != nil {
		return err
	}
	resolved, err := resolve.Install(m, root)
	if err != nil {
		return err
	}

	importPaths := []string{m.ProtoDir()}
	for _, r := range resolved {
		importPaths = append(importPaths, r.Dir)
	}

	ctx := context.Background()
	for _, target := range m.Generate {
		if err := codegen.Generate(ctx, m, target, importPaths); err != nil {
			return err
		}
		fmt.Printf("generated %s -> %s\n", target.Language, target.Out)
	}
	return nil
}

func runClean() error {
	m, err := loadManifest()
	if err != nil {
		return err
	}
	root, err := cache.Root()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(root); err != nil {
		return fmt.Errorf("removing cache dir %q: %w", root, err)
	}
	fmt.Printf("removed %s\n", root)

	for _, target := range m.Generate {
		outDir := filepath.Join(m.Dir, target.Out)
		if err := os.RemoveAll(outDir); err != nil {
			return fmt.Errorf("removing output dir %q: %w", outDir, err)
		}
		fmt.Printf("removed %s\n", outDir)
	}
	return nil
}

const defaultRegistry = "http://localhost:8080"

func runPublish(args []string) error {
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	registry := fs.String("registry", "", "registry URL (default $PSR_REGISTRY or "+defaultRegistry+")")
	if err := fs.Parse(args); err != nil {
		return err
	}
	registryURL := *registry
	if registryURL == "" {
		registryURL = os.Getenv("PSR_REGISTRY")
	}
	if registryURL == "" {
		registryURL = defaultRegistry
	}

	m, err := loadManifest()
	if err != nil {
		return err
	}
	tarball, err := publish.Pack(m)
	if err != nil {
		return err
	}
	res, err := publish.Publish(context.Background(), registryURL, m, tarball)
	if err != nil {
		return err
	}
	fmt.Printf("published %s@%s to %s (sha256 %s, %d bytes)\n", res.Name, res.Version, registryURL, res.SHA256, res.Size)
	return nil
}
