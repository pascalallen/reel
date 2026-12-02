---
name: verify
description: Run reel's full verification gate, the same script CI runs (ffmpeg present, module verify, gofmt, vet, staticcheck, build without cgo, race tests with coverage, govulncheck), and report pass/fail per step. Use before claiming work is done, before committing, and before opening a PR.
allowed-tools: Bash(bin/verify)
---

# Verify

CI runs one script, `bin/verify`, and so does this skill: the two cannot drift.

```bash
bin/verify
```

It stops at the first failing step. Tests that need `ffmpeg` fail when it is missing; they never skip.

## Report

| Step | Result |
|------|--------|
| ffmpeg present | pass |
| go mod verify | pass |
| gofmt | pass |
| go vet | pass |
| staticcheck | pass |
| go build without cgo | pass |
| go test -race -cover | pass (coverage per package) |
| govulncheck | pass |

Show the full output of the first failing step and mark later steps "not run".

The script never looks at a frame or listens to the soundtrack. After a change to what a frame looks like, render stills with `go run ./cmd/reel still` and look at them in both themes. After a change to the soundtrack, a person listens to a sample.
