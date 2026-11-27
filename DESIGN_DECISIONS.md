# Design Decisions

This document explains how the rewrite differs from the reference prototype at `Onyx.Storage`, and why.

## Problems found in the prototype

Static review of the reference project showed several blockers and design gaps:

1. **Did not compile** — duplicate `HealthCheck` / `ReadyCheck` methods on `core.Storage`; local adapter imported symbols from the wrong package.
2. **Broken error model** — `NewError` always set `Code: "ERROR"`, so helpers like `IsNotFound` never matched the package sentinels.
3. **Forced database** — `New` always opened a database even for file-only workloads.
4. **Non-streaming remote upload** — HTTP client buffered multipart bodies in memory; server used `ParseMultipartForm`.
5. **Auth was a TODO** — middleware accepted every request.
6. **gRPC was a stub** — proto existed; service registration did not.
7. **Weak local safety** — destination truncated before copy finished; path checks were string-based (`..`) without absolute containment; copy ignored context cancellation.
8. **Missing driver imports** — MySQL and SQL Server adapters never imported their drivers.
9. **SQLite via CGO** — `mattn/go-sqlite3` complicated Docker/`CGO_ENABLED=0` builds.
10. **Confusing registries** — registration split across `pkg` and `internal` with incompatible adapter types.
11. **Marketing vs reality** — README claimed metrics/tracing/IPFS/build-passing while those pieces were absent or broken.

## Decisions in this rewrite

### 1. Optional database and file storage

`storage.Config` uses pointers. At least one of `Database` or `FileStorage` is required. Remote server mode still requires file storage because that is the remote product surface.

### 2. Typed errors with real codes

`errors.Error` carries a stable `Code`. Sentinels implement `Is`, so `errors.Is(err, errors.ErrNotFound)` works for wrapped errors.

### 3. Single registry per domain

- `database.Register` / `database.Open`
- `filestorage.Register` / `filestorage.Open`

Factories take typed config structs, not `interface{}` switches scattered through adapters.

### 4. Pure-Go SQLite

`modernc.org/sqlite` replaces CGO SQLite so default local development and Alpine images work with `CGO_ENABLED=0`.

### 5. Atomic local uploads

Write to a temp file in the destination directory, `Sync`, then `Rename`. Interrupted uploads do not leave a truncated final object.

### 5b. SQL catalog is the metadata source of truth

File metadata (content-type, category, size, original name, custom map) lives in `onyx_files` when a database is configured alongside file storage. Local/S3 adapters store object bytes only. Legacy `.onyx-meta.json` sidecars are no longer written; delete still removes them if present.

### 6. Real path containment

After joining `BasePath` and the key, resolve with `filepath.Abs` and require the result to stay under `BasePath` + separator.

### 7. Streaming everywhere remote matters

- Server: `MultipartReader` (or raw body)
- Client: `io.Pipe` + `mime/multipart.Writer`
- gRPC: chunked client/server streams
- Core: `internal/stream.Copy` respects `context.Context`

### 8. Transport factory injection

`storage` does not import `transport` directly. `WithServerFactory(transport.Factory())` keeps the core free of HTTP/gRPC dependency edges while still enabling one-line wiring in `cmd` and examples.

### 9. Working auth, opt-in

`auth.enabled` defaults to false for local demos. When enabled, empty credential lists are rejected at validation time. Constant-time compare is used for secrets.

### 10. No remote SQL

Exposing arbitrary SQL over HTTP/gRPC is a security foot-gun. Embedded mode keeps full SQL. Remote mode is files-first.

### 11. gRPC without protoc in-tree

`transport/grpc/proto/storage.proto` is the contract. The Go server registers services with a JSON codec so the tree stays buildable without generated `pb.go` files. Production teams can generate protobuf stubs from the same `.proto` and swap the codec later. This is an explicit trade-off for bootstrap simplicity.

### 12. Honest observability

Config knobs exist, but this version does not pretend Prometheus/OTel are implemented. Prefer extension points over fake endpoints.

### 13. Go 1.22 module

The prototype `go.mod` claimed `go 1.27.0` while the Dockerfile used 1.22. This module targets Go 1.22.

### 14. Public package layout

Prefer `storage`, `database`, `filestorage`, `client`, `errors` at module root over a deep `pkg/` mirror of `internal/`. Less type aliasing, clearer import paths.

## Explicit non-goals (v0.2)

- ORM / migrations / repository patterns
- Azure Blob / GCS / IPFS adapters (extension points only)
- Full OpenTelemetry exporter bundle
- Multi-tenant authorization policy engine
- Presigned URL helpers (can be added per provider later)

## Migration notes from the prototype

| Prototype | Rewrite |
|-----------|---------|
| `pkg/storage.New` | `storage.New` |
| Always-on DB | Optional `Database` |
| `StartServer(cfg, http, grpc)` | `WithServerFactory` + `StartServer(cfg)` |
| `pkg/types` errors | `errors` package with working codes |
| `mattn/go-sqlite3` | `modernc.org/sqlite` |
| Blank auth middleware | Real API key / bearer checks |
| Client memory buffer | Pipe streaming |
