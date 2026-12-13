# protobuf-schema-registry

An open source schema registry for Protocol Buffers (`.proto`) files.

`protobuf-schema-registry` lets teams publish `.proto` files to a central registry so they can be referenced as versioned, remote packages from other projects — similar to how npm, NuGet, or crates.io work for their respective ecosystems, but for protobuf schemas.

## Why

Protobuf schemas are often shared across many services and repositories, but there's no standard way to distribute and version them independently of the code that uses them. Teams end up copy-pasting `.proto` files, vendoring them via git submodules, or building bespoke tooling. This project aims to provide a standard, pluggable registry for publishing and consuming protobuf packages.

## Key Features

- **Publish packages** — push a set of `.proto` files to the registry as a named, versioned package.
- **Reference remote packages** — depend on published packages from other projects instead of vendoring schema files.
- **Versioning** — packages are versioned so consumers can pin to a specific release and upgrade deliberately.
- **Pluggable storage backends** — bring your own storage (e.g. filesystem, S3-compatible object storage, database) instead of being locked into one provider.

## CLI (`psr`)

A companion CLI, `psr`, resolves protobuf package dependencies declared in a `psr.toml`
manifest, generates code from them, and publishes packages to a registry. See [`examples/psr.toml`](examples/psr.toml) for
the manifest format and `cli/` for the implementation.

Dependencies are local paths only for now. A minimal registry server exists (see below),
but consuming registry dependencies isn't wired up yet (see [issue #3](../../issues/3)).

```bash
cd cli
go build -o psr ./cmd/psr

# From a directory containing a psr.toml:
psr install   # resolve path dependencies into ~/.cache/psr/packages
psr build     # install, then generate code per [[generate]] in psr.toml
psr clean     # remove the local cache and generated output
psr publish   # pack proto_dir and upload [package] name@version to a registry
              # (--registry URL, or $PSR_REGISTRY, default http://localhost:8080)
```

## Local registry demo

`registry/` contains a minimal registry server (filesystem storage, immutable
versions). Docker Compose runs it locally, and the `Makefile` wraps the core commands.
You need Docker, Go and `curl`.

```bash
make demo     # start the registry, publish examples/demo/greeting, list the result
make publish  # publish again (fails with "version already published" until you bump version)
make list     # list packages and their versions
make down     # stop the registry; published packages persist in a Docker volume
make reset    # stop and delete all published packages
make test     # run CLI and registry tests
make help     # all targets
```

Registry HTTP API:

| Method | Path | Description |
|--------|------|-------------|
| `PUT`  | `/v1/packages/{name}/versions/{version}` | Publish a gzipped tarball of `.proto` files (`X-PSR-Description` header optional). `409` if the version exists. |
| `GET`  | `/v1/packages` | List package names. |
| `GET`  | `/v1/packages/{name}/versions` | List versions with metadata (sha256, size, published_at). |
| `GET`  | `/v1/packages/{name}/versions/{version}` | Download the package tarball. |
| `GET`  | `/healthz` | Health check. |

Package names may contain `/` (e.g. `acme/greeting`).

## Status

This project is in early development. A minimal registry and `psr publish` work end to end locally. The storage backend interface ([#2](../../issues/2)), auth ([#7](../../issues/7)) and package format are still being designed. Contributions and design discussions are welcome — see the [issues](../../issues) for ongoing design work.

## Contributing

Issues and pull requests are welcome. If you're interested in a particular area (storage backends, CLI tooling, versioning semantics, etc.), check open issues or start a discussion before submitting large changes.

## License

TBD.
