# Contributing

Thank you for helping. `compress` handles sensitive documents, so every change
is held to the guarantees in the [README](README.md#guarantees).

## Before you start

- **Security issue?** Do not open a public issue. Report it privately; see
  [SECURITY.md](SECURITY.md).
- **Bug or feature?** Open an issue first, so we agree on the change before you
  write it. Never attach a real identity document: reproduce with a synthetic
  image instead.

## Ground rules

- **Offline, always.** No network, no subprocess, no plugin. `internal/archtest`
  fails the build if the binary links `net`, `os/exec` or `plugin`.
- **Deterministic.** Same input and settings give the same output, byte for
  byte. No AI and no learned models.
- **Hexagonal layers.** Rules live in `domain/`, decisions in `usecase/`, I/O in
  `adapter/`. `internal/archtest` checks the import direction. A new media kind
  is a new `internal/<kind>/` module; see the README's Architecture section.
- **Dependencies.** Prefer the standard library. A new third-party module must
  be actively maintained and widely used, and must keep `govulncheck` clean.

## Making a change

```sh
make test    # unit, end-to-end, offline and architecture tests, with -race
make check   # + gofmt, vet, golangci-lint, gosec, govulncheck
make fuzz    # when you touch a parser of untrusted bytes
```

- Add or update tests with the change. New tests call `t.Parallel()`.
- Code that reads untrusted bytes gets a fuzz target (`Fuzz…` in a
  `fuzz_test.go`, listed in `FUZZ_TARGETS` in the Makefile and in
  `.github/workflows/fuzz.yml`).
- Keep the pull request to one topic and describe what changed and why.

## Review and merge

`main` is protected: every change goes through a pull request, the required
checks (`check`, `govulncheck`, `gosec`, `analyze`) must pass, and commits on
`main` are signed (GitHub signs squash merges). The maintainer reviews every
pull request.

By contributing you agree that your contribution is licensed under the
[MIT License](LICENSE) and that you follow the
[Code of Conduct](CODE_OF_CONDUCT.md).
