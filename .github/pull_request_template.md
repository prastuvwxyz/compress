## What and why

<!-- One topic per pull request. Link the issue it closes. -->

## Checklist

- [ ] `make check` passes locally
- [ ] Tests added or updated (new tests call `t.Parallel()`)
- [ ] Parsers of untrusted bytes have a fuzz target
- [ ] Still offline and deterministic (no network, subprocess, plugin or model)
- [ ] README / SECURITY.md updated if behaviour or a guarantee changed
