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
	"github.com/tunnelWithAC/protobuf-schema-registry/cli/internal/registryclient"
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
		err = runInstall(os.Args[2:])
	case "build":
		err = runBuild(os.Args[2:])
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

// registryFlag parses the --registry flag shared by commands that talk to a
// registry, returning the effective registry URL.
func registryFlag(cmd string, args []string) (string, error) {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	registry := fs.String("registry", "", "registry URL (default $PSR_REGISTRY or "+registryclient.DefaultURL+")")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("%s: unexpected argument %q", cmd, fs.Arg(0))
	}
	return registryclient.URL(*registry), nil
}

func install(cmd string, args []string) (*manifest.Manifest, []resolve.Resolved, error) {
	registryURL, err := registryFlag(cmd, args)
	if err != nil {
		return nil, nil, err
	}
	m, err := loadManifest()
	if err != nil {
		return nil, nil, err
	}
	root, err := cache.Root()
	if err != nil {
		return nil, nil, err
	}
	resolved, err := resolve.Install(context.Background(), m, root, registryURL)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range resolved {
		switch {
		case r.Version == "":
			fmt.Printf("resolved %s -> %s\n", r.Name, r.Dir)
		case r.Cached:
			fmt.Printf("resolved %s@%s (cached) -> %s\n", r.Name, r.Version, r.Dir)
		default:
			fmt.Printf("resolved %s@%s (downloaded) -> %s\n", r.Name, r.Version, r.Dir)
		}
	}
	return m, resolved, nil
}

func runInstall(args []string) error {
	_, _, err := install("install", args)
	return err
}

func runBuild(args []string) error {
	m, resolved, err := install("build", args)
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

func runPublish(args []string) error {
	registryURL, err := registryFlag("publish", args)
	if err != nil {
		return err
	}

	m, err := loadManifest()
	if err != nil {
		return err
	}
	ctx := context.Background()
	deps, warnings, err := publish.ResolveDependencies(ctx, m, registryURL)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "psr: warning: "+w)
	}
	tarball, err := publish.Pack(m, deps)
	if err != nil {
		return err
	}
	res, err := publish.Publish(ctx, registryURL, m, deps, tarball)
	if err != nil {
		return err
	}
	fmt.Printf("published %s@%s to %s (sha256 %s, %d bytes)\n", res.Name, res.Version, registryURL, res.SHA256, res.Size)
	return nil
}
