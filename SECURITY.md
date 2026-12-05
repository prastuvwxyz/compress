# Security policy

## Reporting a vulnerability

Please report privately through GitHub's **Report a vulnerability** button on the
repository's Security tab. Do not open a public issue. You will get an answer
within 7 days.

Only the latest release is supported.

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
| Vulnerable dependencies | Four dependencies, all widely used (`golang.org/x/image`, `golang.org/x/sync`, `samber/lo`, `pelletier/go-toml`); `govulncheck` and `gosec` run on every change and daily, CodeQL on every change and weekly; Dependabot watches modules and actions; CI actions are pinned to commit SHAs |
| Vulnerable Go standard library | `go.mod` pins a patched toolchain |

## Out of scope

- A user who passes `--out` pointing into a directory they do not trust.
- Inputs the user is not allowed to read; `compress` has exactly the user's permissions.
