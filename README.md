# compress

[![ci](https://github.com/prastuvwxyz/compress/actions/workflows/ci.yml/badge.svg)](https://github.com/prastuvwxyz/compress/actions/workflows/ci.yml)
[![security](https://github.com/prastuvwxyz/compress/actions/workflows/security.yml/badge.svg)](https://github.com/prastuvwxyz/compress/actions/workflows/security.yml)
[![codeql](https://github.com/prastuvwxyz/compress/actions/workflows/codeql.yml/badge.svg)](https://github.com/prastuvwxyz/compress/actions/workflows/codeql.yml)
[![fuzz](https://github.com/prastuvwxyz/compress/actions/workflows/fuzz.yml/badge.svg)](https://github.com/prastuvwxyz/compress/actions/workflows/fuzz.yml)
[![release](https://img.shields.io/github/v/release/prastuvwxyz/compress)](https://github.com/prastuvwxyz/compress/releases/latest)
[![SLSA 3](https://slsa.dev/images/gh-badge-level3.svg)](https://slsa.dev)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/prastuvwxyz/compress/badge)](https://scorecard.dev/viewer/?uri=github.com/prastuvwxyz/compress)
[![Go Reference](https://pkg.go.dev/badge/github.com/prastuvwxyz/compress.svg)](https://pkg.go.dev/github.com/prastuvwxyz/compress)
[![Go version](https://img.shields.io/github/go-mod/go-version/prastuvwxyz/compress)](go.mod)
[![License: MIT](https://img.shields.io/github/license/prastuvwxyz/compress)](LICENSE)

Local, deterministic file compression. **No network. No AI. No cloud.**

`compress` shrinks files on your own machine with classic, well-understood
algorithms. It is built for sensitive documents (identity cards, passports,
contracts, medical scans) that should never be uploaded to an online
compressor, and for **AI agents**, which can call it as a local tool instead of
sending a user's documents to a cloud service.

Today it compresses **images**. Each media kind lives in its own module, so
other kinds can be added without touching the image code.

## Guarantees

Each guarantee is enforced by code or by a test, not only by this text.

| Guarantee | Enforced by |
|---|---|
| Never opens a network connection or runs another program | `internal/archtest`: the test fails if the binary links `net`, `net/http`, `crypto/tls`, `os/exec` or `plugin` |
| No AI or learned model: same input + same settings = same output, byte for byte | only standard decoders/encoders and Catmull-Rom resampling (`internal/image/adapter/imagecodec`) |
| Output is never larger than the input | `kernel.CapFor`; tested in `internal/kernel` and `internal/image/usecase` |
| Metadata removed (EXIF, GPS location, camera model) | the encoder writes pixels only; tested in `imagecodec` |
| The input is never overwritten, and nothing is written through a symlink | `internal/adapter/fsstore` (temp file + link/rename, `Lstat` checks); tested |
| Output files are owner-only (`0600`) | `fsstore.Write`; tested |
| Hostile files are refused before they exhaust memory | 256 MB input cap, 100-megapixel cap read from the header, WebP frame-size check |
| A malformed file cannot crash the run | every parser of untrusted bytes is fuzzed on each pull request and daily (`fuzz` badge); a panic while compressing one file (in any decoder or library) fails that file only; the batch goes on |
| Release binaries are what this repository built | signed SLSA level 3 provenance on every release |
| Clean security scans | `govulncheck` and `gosec` on every change **and daily** (`security` badge); CodeQL `security-extended` on every change and weekly; OpenSSF Scorecard weekly |

## Install

**Prebuilt binary:** download the archive for your platform from
[Releases](https://github.com/prastuvwxyz/compress/releases/latest) (macOS,
Linux, Windows; amd64 and arm64). Each release has `checksums.txt` and signed
provenance; see [SECURITY.md](SECURITY.md#supported-versions) to verify it.

**With Go:**

```sh
go install github.com/prastuvwxyz/compress/cmd/compress@latest
```

Or from a checkout: `make install`. Both put the binary in `$(go env GOPATH)/bin`
(or `GOBIN`).

> **macOS:** macOS ships an unrelated `/usr/bin/compress` (the 1980s LZW tool).
> Make sure your Go bin directory comes **before** `/usr/bin` in `PATH`, and
> check with `which compress`.

## Use

```sh
compress photo.jpg                          # → photo.min.jpg beside it (preset "standard")
compress --target-kb 200 photo.jpg          # at most 200 KB (1 KB = 1000 bytes, as Finder counts)
compress --preset small ~/scans             # a whole directory, recursively
compress --out ~/Desktop/small ~/scans      # mirror the tree under another directory
compress --json photo.jpg                   # machine-readable report, for scripts and AI agents
compress presets                            # list presets
```

Exit codes: `0` every file written · `1` at least one file failed · `2` bad
arguments or settings (nothing written).

### Presets (images)

| Preset | Long edge | Floor | Quality | Min quality | Target |
|---|---|---|---|---|---|
| `archive` | 2400 px | 2400 px | 92 | 92 | none |
| `standard` (default) | 1600 px | 1200 px | 85 | 70 | 500 KB |
| `small` | 1200 px | 1000 px | 80 | 60 | 200 KB |

Why these numbers: an ID-1 card (identity card, driving licence) is 85.6 × 54 mm,
so 1000 px across the card is about 300 dpi, the usual floor for reading small
print. A photo rarely fills its frame with the card, so the caps are larger.

### Settings

Every preset value can be changed with a flag or in a TOML file
(`--config`, see [`compress.example.toml`](compress.example.toml)).
Precedence, lowest first: preset → config file → flags.

| Flag | Config key (`[image]`) | Meaning |
|---|---|---|
| `--preset` | `preset` | starting point |
| `--format` | `format` | `jpeg` or `png` |
| `--max-long-edge` | `max_long_edge` | longest side in px; downscale only |
| `--min-long-edge` | `min_long_edge` | never shrink below this to meet the target |
| `--quality` | `quality` | JPEG quality to start from |
| `--min-quality` | `min_quality` | lowest JPEG quality allowed |
| `--target-kb` | `target_kb` | size target; 0 = only "never larger than the input" |
| `--grayscale` | `grayscale` | drop colour |
| `--out`, `-o` | | output directory |
| `--force` | | replace existing outputs (never through a symlink) |
| `--workers` | | files in parallel (default: CPU count) |
| `--json` | | JSON report |

Inputs: JPEG, PNG, WebP, BMP, TIFF, recognised by their content, not their
name. HEIC is not supported (it would need cgo); on macOS convert first with
`sips -s format jpeg in.heic --out in.jpg`.

## How an image is compressed

1. **Upright:** the EXIF orientation is applied (phones store photos sideways).
2. **Downscale** to `max_long_edge` with Catmull-Rom (bicubic). Never upscale.
3. **Quality search:** the highest JPEG quality in `[min_quality, quality]` that
   fits the cap (binary search). The cap is the target, or the input's own size
   if that is smaller.
4. **Shrink** 10 % per round if `min_quality` is not enough, never below
   `min_long_edge`. If the cap still cannot be met, the smallest permitted
   output is written and reported as `target not met`: readable content wins
   over the size target.
5. **Write** without metadata, atomically, owner-only.

## For AI agents

Run `compress --json <paths>` and read `items[].ok`, `items[].output`,
`items[].output_bytes`, `items[].target_met` and `summary`. Nothing leaves the
machine, and the agent never needs to see or upload the file's content.

## Architecture

Hexagonal, one module per media kind, enforced by `internal/archtest`:

```
cmd/compress/                    wiring only
internal/
  kernel/                        shared kernel (standard library only): size cap, media kinds, output names
  image/
    domain/                      settings, presets, geometry: pure rules
    port/                        Codec, Transformer
    usecase/                     which size, which quality
    adapter/imagecodec/          decoders/encoders, EXIF orientation, resampling
  batch/
    domain/                      request, jobs, report, errors
    port/                        Store, Compressor, Runner
    usecase/                     expand inputs, name outputs, overwrite policy, route by kind
  adapter/
    fsstore/                     local files: safe reads and writes
    config/                      TOML
    cli/                         flags in, table/JSON out
  archtest/                      offline + layer-boundary tests
```

Adding a media kind means adding `internal/<kind>/{domain,port,usecase,adapter}`,
its signatures in `kernel/media.go`, and one line in `cmd/compress/main.go`.

## Development

```sh
make test    # unit, end-to-end, offline and architecture tests, with -race
make check   # + gofmt, vet, golangci-lint, gosec, govulncheck
make fuzz    # every fuzz target for FUZZTIME (default 30s) each
```

Releases: push a tag `vX.Y.Z` on `main`; the release workflow tests, builds and
publishes with [GoReleaser](.goreleaser.yaml), then signs SLSA provenance.
Release tags cannot be moved or deleted.

The Go toolchain is pinned in `go.mod` to a patched release.

## Security

Status badges at the top of this page:

| Badge | What it checks | When |
|---|---|---|
| ci | formatting, vet, tests with `-race` (including the offline and architecture tests), golangci-lint | every push and pull request |
| security | `govulncheck` (known CVEs in dependencies and the Go standard library) and `gosec` (insecure code patterns) | every push, pull request, and **daily**, so a newly published CVE turns it red without a code change |
| codeql | GitHub CodeQL, `security-extended` queries | every push, pull request, and weekly |
| fuzz | Go native fuzzing of the EXIF, WebP and image decoders and the size/path arithmetic | 20 s per target on every pull request, 5 min per target daily |
| OpenSSF Scorecard | the repository's security practices: pinned dependencies, token permissions, code review, … | weekly and on `main` |

Findings from gosec, CodeQL and Scorecard are listed in the repository's Security tab.

Staying current: Dependabot checks Go modules daily and GitHub Actions weekly;
patch and minor updates merge themselves once every required check passes,
major updates wait for review.

See [SECURITY.md](SECURITY.md). Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
License: [MIT](LICENSE).
