# Onyx.Storage

Unified Go storage infrastructure for **file/object storage** with an optional **SQL metadata catalog**, usable as an embedded library or a standalone HTTP/gRPC service.

> **Project status: early, work in progress.** The API is not yet stable.
> Expect breaking changes before v1.
>
> Active development happens on the **`develop`** branch. The `main` branch only
> holds this project's introduction. See the
> [`develop` branch](https://github.com/MahdiPezeshkian/onyx-storage/tree/develop)
> for the source.

## Features

- **Object storage:** Local filesystem, S3, MinIO (S3-compatible) — bytes only
- **File catalog (SQL):** PostgreSQL, MySQL, SQL Server, SQLite — searchable metadata (`onyx_files`)
- **Streaming uploads/downloads** — no full-object buffering in core, HTTP, or the Go client
- **Embedded mode** — import and use in-process; no ports opened unless you ask
- **Service mode** — standalone binary with HTTP `/v1/files` and streaming gRPC
- **Auth** — API key / bearer token middleware (disabled until configured)
- **Safety** — path containment for local storage, atomic local writes, typed errors

## Model

```text
Upload → write object bytes → insert catalog row (rollback object if insert fails)
Search → SQL catalog (category, content_type, key prefix, dates)
Download → load object by key (enrich headers from catalog when present)
```

When both `database` and `file_storage` are configured, the catalog is enabled by default.
Object-only mode (no DB) still works; Search is unavailable.

## Install

```bash
go get github.com/MahdiPezeshkian/onyx-storage@v0.1.0
```

To track the development version instead, use `@develop`.

**Migrating an existing application:** the module path was previously
`github.com/onyx/onyx-storage`. Change the module prefix in every Go import to
`github.com/MahdiPezeshkian/onyx-storage`, keeping package suffixes such as
`/storage` and `/adapters/local`. Update the dependency path in your `go.mod`
(including any `replace` directives) and run `go mod tidy`. Package names and APIs
are unchanged.

Import adapters you need:

```go
import (
    _ "github.com/MahdiPezeshkian/onyx-storage/adapters/local"
    _ "github.com/MahdiPezeshkian/onyx-storage/adapters/postgres"
)
```

## Embedded usage (catalog + local files)

```go
store, err := storage.New(storage.Config{
    Database: &database.Config{
        Driver: "postgres",
        DSN:    "host=localhost user=app password=secret dbname=app sslmode=disable",
    },
    FileStorage: &filestorage.Config{
        Driver: "local",
        Local:  &filestorage.LocalConfig{BasePath: "./data/files"},
    },
})
defer store.Close()

_, err = store.Files().Upload(ctx, storage.UploadInput{
    Key: "images/avatar.jpg", Reader: r, ContentType: "image/jpeg",
    Category: "image", Size: -1,
})

rows, err := store.SearchFiles(ctx, storage.SearchFilter{Category: "image", Limit: 50})
```

## HTTP API (v1)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Liveness |
| GET | `/ready` | Readiness (configured deps) |
| POST | `/v1/files` | Upload (`multipart/form-data` or raw body + `X-Object-Key`) |
| GET | `/v1/files/{key}` | Download (supports `Range`) |
| HEAD | `/v1/files/{key}` | Stat (catalog when enabled) |
| DELETE | `/v1/files/{key}` | Delete catalog row + object |

## Configuration

See `config.example.yaml`. Catalog table defaults to `onyx_files` (`catalog.table`).

## Docs

- [ARCHITECTURE.md](ARCHITECTURE.md)
- [DESIGN_DECISIONS.md](DESIGN_DECISIONS.md)

## License

MIT
