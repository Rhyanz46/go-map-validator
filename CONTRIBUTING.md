# Contributing Guidelines

Thank you for your interest in contributing to our project! We greatly appreciate contributions from the community.

## Issues

If you find a bug, have an idea for a new feature, or want to suggest an improvement, please open an [Issue](https://github.com/Rhyanz46/go-map-validator/issues) in this repository. Be sure to clearly explain the issue and provide any relevant additional information.

For security vulnerabilities, do not open an issue. Follow the [security policy](SECURITY.md) instead.

## Code Contributions

If you'd like to contribute code, here are the general steps you should follow:

1. Fork this repository.
2. Create a new branch for your feature or fix: `git checkout -b new-feature`.
3. Make the necessary changes.
4. Ensure your code follows the applicable style and standards.
5. Test your changes.
6. Commit your changes: `git commit -m "Add new feature"`.
7. Push your branch to GitHub: `git push origin new-feature`.
8. Create a Pull Request (PR) to the main repository.

We will review your PR as soon as possible. Please be patient, and we'll do our best to respond to every contribution.

## Development & Release Process

This section documents how the library is developed and released so the team can
work consistently.

### Branching & versioning

- `dev` is the working branch; `main` is the release branch.
- Land work on `dev`, then open a PR `dev` → `main`.
- Merging to `main` does not release anything. A maintainer starts each release (see [Releasing](#releasing)).
- Versioning is incremental patch `v0.0.x`, and the changelog follows the [Keep a Changelog](https://keepachangelog.com/) format.
- **The release workflow creates the version tag. Do not create tags manually.**

### Test-first (TDD)

- Add new behavior and bug fixes **test-first**: write a test that reproduces the
  bug and confirm it **fails** before implementing the fix. This proves the bug is
  real and locks in a regression guard.
- Fix the root cause, minimally — avoid symptom patches and unrelated refactors.

### Verification gate (run before every commit)

All three must be clean:

```bash
make tests          # full suite
go vet ./...        # static checks
go test -race ./... # race detector
```

Pull requests to `main` and `dev` also run `go build`, `go vet`, and
`go test -race` in CI (`.github/workflows/test.yml`), on Go 1.20 (the minimum
version the library supports) and on the latest stable Go. The `test` check
passes only when both versions pass. The run summary shows the total test
coverage of `./map_validator`; run `make test-for-publish` to see it locally.

### Docs to keep in sync

When the public API or behavior changes, update:

- `CHANGELOG.md` — entry under `## [Unreleased]` (Added / Fixed / Internal / Migration notes).
- `README.md` — feature docs and Quick Start.
- `AI_GUIDE.md` — guidance for AI agents generating validation code.
- `llms.txt` (pointer-style) and `llms-full.txt` (self-contained) — AI-agent digests; keep the constructor catalog and critical sections current.

For pure internal bug fixes, `CHANGELOG.md` + tests are usually enough.

### Releasing

Releases are made by the **Release** workflow (`.github/workflows/go.yml`), and
only when a maintainer starts it:

1. Find the highest `vX.Y.Z` tag to work out the next version. For a patch
   release, `v0.0.9` is followed by `v0.0.10`.
2. In `CHANGELOG.md`, rename `## [Unreleased]` to `## [vX.Y.Z]` with that
   version, and merge the change to `main`.
3. On GitHub, open **Actions > Release > Run workflow**, keep the branch on
   `main`, and choose `patch` (default), `minor`, or `major`.

The workflow computes the version from the tags, runs the same checks as a pull
request, then creates the tag and the GitHub release with generated notes. It
stops without releasing if the branch is not `main`, a check fails, or
`CHANGELOG.md` has no heading for the new version.

## License

By contributing to this project, you agree that your contributions will be licensed under the [project's license](https://github.com/Rhyanz46/go-map-validator/blob/main/LICENSE).

## Contact

If you have any questions or need further assistance, feel free to contact us at [rianariansaputra@gmail.com] or [join our telegram](https://t.me/addlist/Wi84VFNkvz85MWFl)

Thank you for your contribution!
