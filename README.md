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

Dependencies are exact versions fetched from a registry, local paths, or both:

```toml
[dependencies]
"acme/greeting" = { version = "0.1.0" }                              # default registry
"acme/billing"  = { version = "2.0.0", registry = "https://..." }    # explicit registry
"acme/common"   = { path = "../acme-common-proto", version = "1.0.0" } # build from path, publish as 1.0.0
"acme/scratch"  = { path = "../scratch-proto" }                      # local only: can't be published
```

**Dependencies are part of a published version.** `psr publish` writes a generated
`psr.json` into the package tarball recording every dependency's exact version and
sha256 (and its `registry`, only when set explicitly). Because it's inside the tarball,
the version's checksum covers it, so changing a dependency (adding, removing or
re-pinning one) means publishing a new version. Before uploading, `psr publish`:

- rejects path-only dependencies, which consumers couldn't resolve;
- checks each dependency's version is published in the registry it resolves from (its own
  `registry`, otherwise the publish target), and fails with "publish it first" if not;
- for `path` + `version` dependencies, warns if the local files differ from the published
  version (local builds use the path; the package is published against the version);
- if the version already exists with different dependencies, says what changed and asks
  for a version bump.

Registry versions are immutable, so once a version is cached `install`/`build` reuse it
without contacting the registry (and work offline). Version ranges and a lockfile are not
supported yet (see [#5](../../issues/5)).

```bash
cd cli
go build -o psr ./cmd/psr

# From a directory containing a psr.toml:
psr install   # resolve dependencies into ~/.cache/psr/packages ($PSR_CACHE_DIR)
psr build     # install, then generate code per [[generate]] in psr.toml
psr clean     # remove the local cache and generated output
psr publish   # pack proto_dir and upload [package] name@version to a registry

# install/build/publish take --registry URL (else $PSR_REGISTRY, else http://localhost:8080)
```

## Local registry demo

`registry/` contains a minimal registry server (filesystem storage, immutable
versions). Docker Compose runs it locally, and the `Makefile` wraps the core commands.
You need Docker, Go and `curl`.

```bash
make demo        # start the registry, publish examples/demo/greeting, list the result
make demo-build  # build examples/demo/hello-service, which imports acme/greeting from the registry
make demo-clean  # remove the demo's package cache (./.psr-cache) and generated code
make publish     # publish again (fails with "version already published" until you bump version)
make list        # list packages with their latest version
make down        # stop the registry; published packages persist in a Docker volume
make reset       # stop and delete all published packages
make test        # run CLI, registry and UI tests
make integration-test  # run API integration tests against a throwaway registry
make help        # all targets
```

`make demo-build` shows the consuming side. `examples/demo/hello-service/proto/acme/hello/v1/hello.proto`
imports `acme/greeting/v1/greeting.proto`, which isn't in that package. It comes from the
`"acme/greeting" = { version = "0.1.0" }` dependency, which `psr build` downloads from the
registry and caches before generating Go code into `examples/demo/hello-service/gen/go`. The
target publishes `acme/greeting` first if needed and installs `protoc-gen-go` into `./bin`.

Registry HTTP API:

| Method | Path | Description |
|--------|------|-------------|
| `PUT`  | `/v1/packages/{name}/versions/{version}` | Publish a gzipped tarball of `.proto` files plus a root `psr.json` (name, version and `dependencies`; required). `X-PSR-Description` header optional. `400` if invalid, `409` if the version exists. |
| `GET`  | `/v1/packages` | List packages with their latest version (highest semver), description, version count and last-published time. |
| `GET`  | `/v1/packages/{name}/versions` | List versions with metadata (sha256, size, published_at, dependencies). |
| `GET`  | `/v1/packages/{name}/versions/{version}` | Download the package tarball. |
| `GET`  | `/v1/packages/{name}/versions/{version}/files` | List the `.proto` files in a version (path and size); `psr.json` is served as metadata instead. |
| `GET`  | `/v1/packages/{name}/versions/{version}/files/{path}` | Get one file's contents as `text/plain`. |
| `GET`  | `/healthz` | Health check. |

Package names may contain `/` (e.g. `acme/greeting`).

### Integration tests

`make integration-test` checks the registry API black-box, as it ships. It builds the
registry image, starts it as a separate compose project (`psr-integration`, defined in
`docker-compose.integration.yml`) on port `18080`, runs the Go suite in
`tests/integration/` against it over HTTP, then removes it. The throwaway registry has no
volume, so every run starts empty, and your `make up` stack and its data are never
touched. Both can run at the same time.

- `INTEGRATION_PORT=19090 make integration-test` uses another port.
- `KEEP=1 make integration-test` leaves the registry running for debugging; remove it
  with `make integration-down`.
- On failure the target prints the registry's logs before tearing down.
- To run the suite against any registry: `cd tests/integration && PSR_INTEGRATION_URL=http://host:port go test -count=1 ./...`.
  Package names are unique per run (`it-<timestamp>/...`), but published versions can't
  be deleted, so the test packages stay in that registry. Without the variable the suite
  skips.

Running these in CI is tracked in [#21](../../issues/21).

## Registry UI

`ui/` is a React app for browsing the registry (in progress; see [#9](../../issues/9) and
[the architecture notes](docs/registry-ui-architecture.md)). `make up` builds it into a
container that serves the app and proxies the registry API:

```bash
make up        # registry on :8080, UI on http://localhost:3000
make ui-dev    # Vite dev server with hot reload, proxied to the registry on :8080 (needs Node 22+)
make ui-test   # lint, typecheck and test the UI
```

## Status

This project is in early development. A minimal registry and `psr publish` work end to end locally. The storage backend interface ([#2](../../issues/2)), auth ([#7](../../issues/7)) and package format are still being designed. Contributions and design discussions are welcome — see the [issues](../../issues) for ongoing design work.

## Contributing

Issues and pull requests are welcome. If you're interested in a particular area (storage backends, CLI tooling, versioning semantics, etc.), check open issues or start a discussion before submitting large changes.

## License

TBD.
