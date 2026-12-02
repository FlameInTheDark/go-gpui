# Releases and versioning

go-gpui is a Go module, versioned with Git tags. Consumers depend on the tagged
module; there are no release binaries or installers.

## How a release happens

Continuous integration runs on every pull request and on every push to `main`:

- `go build ./...` on Linux and Windows.
- `go test ./...` on Linux.
- `go test ./...` on Windows with a small skip list for tests that assert
  metrics from fonts the Windows runner does not have.

After a successful push to `main`, a release job runs
[semantic-release](https://semantic-release.gitbook.io/). It reads commits since
the last tag, decides the next version, creates a `v*` tag and publishes a
GitHub release with generated notes. The workflow needs `contents: write`; the
repository settings must allow the workflow token to create tags and releases.

A push that contains no release-triggering commit does not create a release.
Documentation-only and chore-only changes are therefore safe to merge.

## Commit messages

Releases are derived from [Conventional Commits](https://www.conventionalcommits.org/):

| Prefix | Effect |
| --- | --- |
| `fix:` | Patch release. |
| `feat:` | Minor release. |
| `feat!:` or a `BREAKING CHANGE:` footer | Major release. |
| `docs:`, `chore:`, `test:`, `refactor:` | No release on their own. |

Write the subject in the imperative mood and put the user-visible effect in the
body. The generated notes are the release announcement, so a message such as
`fix: keep focus after closing a prompt` is more useful than `fix stuff`.

## Consuming a version

```sh
go get github.com/FlameInTheDark/go-gpui@latest
go get github.com/FlameInTheDark/go-gpui@v0.3.1
```

The module has no `v2` path yet. If a release introduces a breaking API change,
the module path and every import must gain a `/v2` suffix before the tag is
published, following Go's
[major-version rules](https://go.dev/ref/mod#major-version-suffixes). Without
that suffix Go cannot consume the new major version at the old path. Coordinate
the change with a major-version commit so the release job produces the matching
tag.

While the module is at `v0`, Go treats every minor release as potentially
breaking. Pin a version in `go.mod` and update deliberately.

## Trying unreleased code

```sh
go get github.com/FlameInTheDark/go-gpui@main
```

`@main` resolves to a pseudo-version for the current commit. It is fine for
testing a fix; depend on a tagged release for anything you ship.

## Local development

The two modules are developed side by side. `go-gpui-kit` imports the core
module through a local `replace`:

```go
replace github.com/FlameInTheDark/go-gpui => ../go-gpui
```

A `go.work` file at the repository root joins them, so `go build ./...` and
`go test ./...` work in either module without publishing a version. Remember to
run commands from inside the module you are changing.

## Compatibility

- Go 1.23 or newer is required.
- Windows and Linux have native backends; other systems can use the headless
  backend.
- The public API is the exported identifiers of the module's packages.
  `internal` packages and packages under `platform/internal` are not part of the
  contract.
- The `go-gpui-kit` module has its own release cadence and pins a `go-gpui`
  version. A kit release that needs a newer core is annotated in its notes.

## Reporting a release problem

If a tag does not appear, or the generated notes are wrong:

1. Check that the push reached `main` and that the verify job passed.
2. Check the commit subjects since the previous tag; a non-conventional message
   is ignored by the analyzer.
3. Re-run the release job from the Actions tab. It is safe to re-run after a
   transient failure; it does not retag an existing version.

See [Troubleshooting](troubleshooting.md) for build and test failures.
