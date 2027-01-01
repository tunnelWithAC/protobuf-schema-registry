# Registry API integration test spec

This spec describes what the black-box suite in this directory checks. It must match the
tests as they are: when a test is added, removed or its assertions change, update the
matching section here in the same change.

## How the suite runs

- **Target:** a live registry at `$PSR_INTEGRATION_URL`. Without it, the suite skips.
- **Locally:** `make integration-test` builds the registry image and runs it as a
  throwaway compose project (`psr-integration`, `docker-compose.integration.yml`) on
  port `18080` with no volume. It runs `go test -count=1 -v ./...` here, prints the
  registry logs on failure, and always tears down. `KEEP=1` keeps the registry running;
  `make integration-down` removes it.
- **Isolation:** every package name is prefixed with a run-unique `it-<unixnano>/`
  (`pkg()` in `main_test.go`), so the suite can run against a registry that already has
  data. Published versions can't be deleted, so test packages remain in a long-lived
  registry.
- **Black-box:** the module is stdlib-only and talks to the registry over HTTP, with no
  imports from `registry/`. Packages are built like `psr publish` builds them: a
  gzipped tar with a root `psr.json` (`name`, `version`, `dependencies`) plus `.proto`
  files (`tarball()` in `helpers_test.go`). `rawTarball()` builds deliberately invalid
  uploads.
- **CI:** not yet run in CI/CD; tracked in #21.

## Test cases

### `TestHealth`
| Request | Expect |
|---|---|
| `GET /healthz` | `200`, body `ok\n` |

### `TestPublishAndRepublish`
Publishes `<prefix>/greeting@0.1.0` (one `.proto`, no dependencies, description
`Greeting contract`).

| Step | Expect |
|---|---|
| `PUT …/versions/0.1.0` | `201`. Metadata has the right `name`/`version`, `sha256` of the uploaded bytes, `size` equal to the upload length, the `X-PSR-Description` text, `dependencies` an empty object (`{}`, not missing), and a non-zero `published_at` |
| Republish the identical tarball | `409` |
| Republish with changed file content | `409` |
| `GET …/versions` | Still exactly one version, with the original `sha256` |

### `TestListPackagesLatestBySemver`
Publishes `<prefix>/billing` at `0.1.0`, then `0.2.0`, then `0.1.1`, with descriptions
`first`, `second` and `patch`.

| Check | Expect |
|---|---|
| Its entry in `GET /v1/packages` | `latest` is `0.2.0` (highest semver, not the last published), `versions` is `3`, `description` is `second` (the latest version's), and `published_at` equals the `0.1.1` publish time (the most recent) |
| `GET …/versions` | Versions `0.1.0`, `0.1.1` and `0.2.0`, each with `name`, `sha256`, `size`, `published_at` and `dependencies` present |

### `TestDownload`
Publishes `<prefix>/download@1.0.0`.

| Request | Expect |
|---|---|
| `GET …/versions/1.0.0` | `200`, body byte-identical to the upload, `Content-Type: application/gzip`, `X-PSR-SHA256` equal to the published sha256, and `Content-Disposition: attachment; filename="<name with / → _>_1.0.0.tar.gz"` |

### `TestFiles`
Publishes `<prefix>/files@0.1.0` with `acme/greeting/v1/greeting.proto`,
`acme/versions/v1/old.proto` (a `versions` directory, to check routing) and an empty
`empty.proto`.

| Request | Expect |
|---|---|
| `GET …/files` | `200` JSON for that name and version, listing exactly the three `.proto` paths, sorted, with `psr.json` excluded. `greeting.proto` has its correct `size` |
| `GET …/files/<path>` for each file | `200`, exact content (including the empty file), `Content-Type: text/plain; charset=utf-8`, `X-Content-Type-Options: nosniff` |
| `GET …/files/acme/missing.proto` | `404` |
| `GET …/files/psr.json` | `404` (served as version metadata, not a file) |

### `TestDependenciesAreRecorded`
Publishes `<prefix>/common@1.2.0`, then `<prefix>/consumer@0.1.0` depending on:
- `<prefix>/common` `1.2.0`, with the sha256 the registry returned for it;
- `other/types` `2.0.0`, with `registry: https://psr.example.com`.

| Check | Expect |
|---|---|
| Publish response | `dependencies` holds both entries exactly (`version`, `sha256`, and `registry` only on the external one) |
| `GET …/versions` for the consumer | The same two dependencies |

### `TestPublishValidation`
Each upload targets `<prefix>/invalid@0.1.0` and must return `400` with a JSON body
containing `"error"`:

| Case | Upload |
|---|---|
| not gzip | Arbitrary bytes |
| no psr.json | Tarball with only a `.proto` |
| psr.json wrong name | `psr.json` names a different package |
| psr.json wrong version | `psr.json` says `9.9.9` |
| no dependencies key | `psr.json` without `dependencies` |
| non-proto file | Valid `psr.json` and `.proto`, plus `run.sh` |
| no proto files | Only `psr.json` |
| traversal | Entry `../escape.proto` |
| bad dependency sha | Dependency `sha256` is `nope` |
| dependency range | Dependency version `^1.0.0` |
| bad version in URL | `PUT …/versions/latest` |

Afterwards, nothing may have been stored: the package is absent from `GET /v1/packages`,
and `GET …/versions` returns `404`.

### `TestNotFoundAndMethods`
Publishes `<prefix>/routes@0.1.0`.

| Request | Expect |
|---|---|
| `GET` versions of a never-published package | `404` |
| `GET …/versions/9.9.9` (unknown version) | `404` |
| `GET …/versions/9.9.9/files` | `404` |
| `GET /v1/packages/<name>` (no `/versions`) | `404` |
| `GET /v1/nope` | `404` |
| `DELETE …/versions/0.1.0` | `405`, `Allow: GET, PUT` |
| `POST …/versions` | `405`, `Allow: GET` |
| `PUT …/versions/0.1.0/files` | `405`, `Allow: GET` |
| `PUT …/versions/0.1.0/files/x.proto` | `405`, `Allow: GET` |

Afterwards, the package still has its one version, so the refused `DELETE` removed
nothing.

## Not covered yet
Tracked in #21:
- running in CI/CD;
- persistence across a registry restart;
- the UI container's nginx proxy (`/v1` through `:3000`, SPA fallback);
- `psr` CLI flows (`publish`, `install`, dependency checks).
