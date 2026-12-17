# Registry UI: architecture and core libraries

Status: accepted · Tracking issue: [#9](https://github.com/tunnelWithAC/protobuf-schema-registry/issues/9) ·
Design canvas: [Registry UI proposal](https://claude.ai/artifact/TFMuwsi1CLPK5YhxD12qpz)

## Context

Issue #9 scopes a web UI for browsing packages published to the registry. The design
proposes three screens: the package list, package detail, and a version file viewer.
This document records how the UI is built so the screens can be delivered one PR at a time.

## Decisions

### Deployment: a separate UI container

```
browser ──► ui container (nginx :3000)
              ├─ /                 → static React build (SPA fallback to index.html)
              └─ /v1/*, /healthz   → proxy_pass http://registry:8080
registry container (:8080, also exposed for the psr CLI)
```

- nginx reverse-proxies the API, so the UI is **same-origin** with it. That means the registry
  needs no CORS support and the build has no API URL baked in.
- In development, Vite's dev server proxies `/v1` and `/healthz` to `$PSR_REGISTRY`
  (default `http://localhost:8080`). `make up` followed by `make ui-dev` gives hot reload
  against a real registry.
- The UI lives in `ui/`, alongside `cli/` and `registry/`, as an independent project.

### Libraries

| Concern | Choice | Why |
|---|---|---|
| Build / dev server | Vite + TypeScript (strict) | Standard React tooling with fast HMR and a built-in dev proxy |
| UI | React 19 | |
| Routing | React Router (library mode, `createBrowserRouter`) | Splat routes handle package names that contain `/`; no framework or SSR needed |
| Server state | TanStack Query | Caching, loading/error states and prefetching. Published versions are immutable, so per-version data can be cached aggressively |
| Styling | Tailwind CSS v4 | Design-canvas tokens live in `@theme` (`ui/src/index.css`) |
| Fonts | Fontsource (Inter, JetBrains Mono, Space Grotesk) | Self-hosted, with no third-party font CDN |
| Syntax highlighting | Shiki (fine-grained core + `proto` grammar), lazy-loaded | Accurate protobuf highlighting without bloating the list page. Added with the file viewer |
| Icons | lucide-react | Tree-shakable stroke icons |
| Testing | Vitest + Testing Library + MSW | MSW mocks `/v1` at the network level, so tests exercise the real fetch client |
| Lint / format | ESLint (typescript-eslint, react-hooks) + Prettier | |

Deliberately left out: no component library (native controls match the design), no
global state library (Query cache plus URL state is enough), and no SSR framework (it would
add a Node server for no benefit).

### URLs

UI URLs mirror the API. The `versions` segment, which the registry forbids in package names,
separates the name from the version and file path:

- `/` lists packages (search and sort live in the query string)
- `/packages/acme/greeting` shows package detail
- `/packages/acme/greeting/versions/0.1.0` shows the version view
- `/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto` shows one file

`ui/src/routes/packagePath.ts` parses and builds these, splitting on the first `versions` segment.

### Registry API additions (delivered with the screens that need them)

- `GET /v1/packages` returns per-package summaries (latest version, description, version
  count, last published) instead of bare names, so the list page doesn't make N+1 requests.
- `GET /v1/packages/{name}/versions/{version}/files` lists the files in a version.
- `GET /v1/packages/{name}/versions/{version}/files/{path}` serves a raw `.proto` file.
- Routing fix: the API splits on the first `/versions/` too, so file paths containing a
  `versions` directory work.

## Delivery

Each item is its own PR, stacked in order:

1. Scaffolding: app shell, routing, API client, test harness, container, CI (no screens)
2. Packages list screen, plus the `GET /v1/packages` summaries
3. Package detail screen
4. Version file viewer screen, plus the file endpoints and routing fix

Out of scope for now: rendered descriptor docs, version diffs and breaking-change checks,
the dependency graph, and auth-aware views (#7).
