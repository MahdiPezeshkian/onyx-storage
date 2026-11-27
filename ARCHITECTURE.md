# Architecture

## Goal

Onyx.Storage is infrastructure, not an application framework. It gives Go programs a single place to obtain:

1. Stream-oriented object storage (logical keys) for file **bytes**
2. SQL **file metadata catalog** (`onyx_files`) for fast search by type/category/dates
3. Optional pooled SQL for host queries, and optional remote HTTP/gRPC for file ops

The core must not know about consumer domain models, ORMs, or `Onyx.Data`.

## Deployment modes

```text
                    ┌─────────────────────┐
                    │   storage.Storage   │  ← single core
                    └──────────┬──────────┘
               ┌───────────────┼───────────────┐
               ▼               ▼               ▼
          Embedded API    HTTP /v1/files    gRPC streams
               │               │               │
               └───────┬───────┴───────┬───────┘
                       ▼               ▼
                 catalog.*        filestorage.*
                       │               │
                 onyx_files      local s3 minio
                       │
                 database.* (postgres/mysql/…)
```

- **Embedded:** `storage.New` opens providers; no sockets.
- **Service:** same `storage.New`, then `StartServer` via `transport.Factory`.
- **Client SDK:** HTTP client mirrors `filestorage.FileStorage` method shapes.

## Package boundaries

| Package | Visibility | Responsibility |
|---------|------------|----------------|
| `storage` | public | Facade, lifecycle, managed files+catalog, optional server |
| `catalog` | public | `onyx_files` schema + Insert/Get/Delete/Search |
| `database` | public | SQL contracts + `Register`/`Open` |
| `filestorage` | public | Object contracts + `Register`/`Open` |
| `errors` | public | Stable codes + `errors.Is` sentinels |
| `client` | public | Remote HTTP SDK |
| `adapters/*` | public (side-effect imports) | Driver wiring only |
| `transport` | public | HTTP/gRPC adapters over core |
| `internal/*` | private | keys, streaming copy, auth, sql wrap, YAML load |

Adapters never import `transport`. Transports never contain provider logic. The facade does not import concrete adapters.

## Object key model

Applications pass logical keys such as `users/123/avatar.jpg`.

- Validation/normalization lives in `internal/keys` (slash form, reject `..`, absolute paths, control chars).
- Local adapter maps keys under `BasePath` and re-checks containment with `filepath.Abs` + prefix.
- S3/MinIO use the key as the object key unchanged after normalization.

## File metadata catalog

When both `database` and `file_storage` are configured (and `catalog.enabled` is not false):

1. `storage.New` migrates table `onyx_files` (override with `catalog.table`).
2. `Files()` returns a managed facade: Upload writes object then catalog row; failed insert deletes the object.
3. `Stat` / Search / listing use SQL; Download enriches content-type from the catalog.
4. Object adapters store **bytes only** — no `.onyx-meta.json` sidecars as source of truth.

`SearchFiles` filters by `category`, `content_type`, key `prefix`, and created-at range.

## Streaming paths

### Upload (embedded)

```text
io.Reader → FileStorage.Upload → provider (io.Copy / S3 uploader)
```

### Upload (HTTP)

```text
HTTP body → MultipartReader / raw body → FileStorage.Upload
```

`ParseMultipartForm` is intentionally avoided so the server does not spool the whole object before the adapter starts writing.

### Upload (client SDK)

```text
io.Reader → io.Pipe + multipart.Writer → HTTP request body
```

### Download

```text
provider → io.ReadCloser → caller / HTTP response / gRPC chunks
```

## Database layer

`internal/sqlstore` wraps `database/sql` once. Adapters only:

1. Resolve DSN + pool settings
2. Blank-import the driver
3. Call `sqlstore.Open(driverName, dsn, pool)`

There is no query builder and no schema migration system.

## Remote security model

- Authentication is transport middleware (`internal/auth`), not inside adapters.
- Arbitrary SQL is **not** exposed remotely.
- Error responses use stable codes; internal paths and DSNs are not returned to clients.
- Local writes use temp file + `Rename` to avoid truncating the destination before success.

## Server lifecycle

1. `storage.New` — open DB/FS
2. `StartServer` — bind listeners, serve in background goroutines
3. Signal / `Close` — shutdown transports with timeout, then close DB

Readiness (`/ready`) pings the database when configured and calls `Healthy` on file adapters that implement it.

## Extensibility

```go
filestorage.Register("gcs", func(cfg filestorage.Config) (filestorage.FileStorage, error) {
    return newGCS(cfg)
})
```

Same pattern for `database.Register`. No reflection-based DI container.

## Observability

Config fields for logging/metrics/tracing exist as extension points. This version does not ship a forced metrics/tracing runtime; hosts can wrap the interfaces or middleware without forking the core.
