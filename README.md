# Onyx.Storage

Onyx.Storage is a file and object storage toolkit for Go. It stores object bytes
on the local filesystem, S3, or MinIO, keeps searchable file metadata in an
optional SQL catalog (PostgreSQL, MySQL, SQL Server, or SQLite), and streams
uploads and downloads. It can be embedded as a library or run as a standalone
HTTP/gRPC service.

It is intended for Go developers who want a small, testable storage layer without
coupling application code to a specific storage backend.

## Project status

Onyx.Storage is early, pre-release software. The API is not stable and there are
no stable releases yet.

## Where the code lives

**Active development happens on the
[`develop`](https://github.com/MahdiPezeshkian/onyx-storage/tree/develop) branch.**
That branch contains the complete library source, tests, documentation, CI
configuration, and runnable examples.

This `main` branch intentionally contains only this introduction. See
[`develop`](https://github.com/MahdiPezeshkian/onyx-storage/tree/develop) for the
project itself, including full setup, usage, and architecture documentation.
