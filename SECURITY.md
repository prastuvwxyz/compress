# Security policy

## Reporting a vulnerability

Report privately at
**https://github.com/prastuvwxyz/compress/security/advisories/new**
(GitHub private vulnerability reporting). Please do not open a public issue,
pull request or discussion for a security problem.

Include what you can: the version (`compress version`), the platform, the input
or a way to build it, and what happened. A file that crashes or hangs
`compress` is a valid report.

## Disclosure process

| Step | Target time |
|---|---|
| Acknowledge the report | 3 days |
| Confirm or reject it, with reasoning | 7 days |
| Fix released for a confirmed issue | 30 days (sooner for anything that leaks data or writes outside the output path) |
| Public advisory, crediting the reporter unless they prefer not | when the fix is released |

Coordinated disclosure: please keep the details private until the advisory is
published, or 90 days after the report, whichever comes first.

## Supported versions

Only the latest release receives fixes. Release binaries carry signed SLSA
provenance; verify one with
[`slsa-verifier`](https://github.com/slsa-framework/slsa-verifier):

```sh
slsa-verifier verify-artifact compress_v0.1.0_darwin_arm64.tar.gz \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/prastuvwxyz/compress --source-tag v0.1.0
```

## Threat model

`compress` processes files that may be sensitive (identity documents) and may be
hostile (crafted to crash or exhaust a decoder). It runs with the user's own
permissions on the user's own machine.

| Threat | Mitigation |
|---|---|
| Content leaves the machine | No networking code is linked; `internal/archtest` fails the build if `net`, `net/http`, `crypto/tls`, `os/exec` or `plugin` enter the binary |
| Location or device data leaks in the output | Outputs carry pixels only; EXIF and other metadata are dropped |
| Others on the machine read the output | Outputs are created `0600` |
| Overwriting the original or another file | An output that resolves to its input is refused; existing outputs need `--force`; symlinks are never written through; writes go to a temp file and are moved into place atomically |
| Decompression bombs | Inputs over 256 MB are refused; images over 100 megapixels are refused from the header before decoding; WebP frame sizes are checked against the canvas; decoded size must match the header |
| Malformed files crash the run | Parsers are fuzzed on every pull request and daily; a panic while compressing one file (in any decoder or library) fails that file only instead of stopping the batch |
| Vulnerable dependencies | Four dependencies, all widely used (`golang.org/x/image`, `golang.org/x/sync`, `samber/lo`, `pelletier/go-toml`); `govulncheck` and `gosec` on every change and daily, CodeQL on every change and weekly; Dependabot updates daily; CI actions pinned to commit SHAs |
| Vulnerable Go standard library | `go.mod` pins a patched toolchain; the daily `govulncheck` fails when a new stdlib CVE is published |
| Tampered release binaries | Built only by the release workflow, with signed SLSA level 3 provenance |

## Out of scope

- A user who passes `--out` pointing into a directory they do not trust.
- Inputs the user is not allowed to read; `compress` has exactly the user's permissions.
