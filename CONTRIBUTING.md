# Contributing to Onyx.Storage

Thanks for your interest in improving Onyx.Storage. This guide covers how to set
up the project, the checks your change must pass, and how to submit it.

## Branching

- **`develop`** is the active development and integration branch. All changes,
  including documentation, tests, and examples, must target `develop`.
- **`main`** intentionally contains only the introductory `README.md`. Do not open
  pull requests against `main`, and do not merge `develop` into `main`.

Create a topic branch from `develop`:

```sh
git checkout develop
git pull
git checkout -b feature/short-description
```

## Development setup

- Install **Go 1.25 or newer**.
- Clone the repository and let Go fetch dependencies:

  ```sh
  go mod download
  ```

- The whole repository is a single module, including the runnable examples under
  `examples/`. No CGO is required; the SQLite adapter is pure Go.

## Required checks

Run these from the repository root before opening a pull request:

```sh
gofmt -l .          # must print nothing
go mod tidy         # must not change go.mod / go.sum
go vet ./...
go build ./...
go test ./...
```

CI runs the same checks plus `go test -race -count=1 ./...`.

## Coding guidelines

- Follow standard Go style. All committed code must be `gofmt`-clean.
- Keep the public API documented. Exported packages, types, functions, and methods
  need Go doc comments; comments should describe behavior, constraints, and
  lifecycle rules, not restate the code.
- Preserve existing comments unless a change specifically concerns them.
- Prefer small, focused changes with tests where behavior is testable.
- Do not add dependencies without discussion; changes to `go.mod` should be
  intentional and minimal.

## Tests

- Add or update tests for behavioral changes.
- Tests run against the local filesystem and in-process SQLite and require no
  external services.
- Do not paper over a failing check to make it pass; investigate the cause first.

## Commit and pull request conventions

- Write clear, imperative commit subjects (for example,
  `Add prefix filter to catalog search`).
- Keep each commit focused on one logical change, and avoid committing unrelated
  edits.
- Open pull requests against `develop` and fill in the pull request template.
- Describe what changed, why, and how you verified it. Note any breaking change to
  the public API explicitly.

## Reporting bugs and requesting features

Use the issue templates under `.github/ISSUE_TEMPLATE`. Include a minimal
reproduction, your Go version, the object storage backend, and the catalog
database, since behavior can depend on them.

## License

Onyx.Storage is released under the [MIT License](LICENSE). By contributing, you
agree that your contributions are licensed under the same terms.
