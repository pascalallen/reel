---
paths:
  - "cmd/**/*.go"
  - "internal/**/*.go"
---

# Go conventions

- **Layers.** `domain` imports the standard library and other `domain` packages, nothing else. `application` imports `domain` and `application`. An `infrastructure` adapter imports `domain` and its own library, never another adapter. `cmd/reel` is the only place that builds adapters. `internal/reel/architecture_test.go` enforces this and fails on a package it cannot place: put new code in an existing package or add its place to the test in the same PR.
- **CQRS shape without a bus** (ADR-0001). A use case is a value type in `application/command` or `application/query` and a handler struct with exported dependencies in `application/command_handler` or `application/query_handler`, built by struct literal in `cmd/reel`. Handlers take `ctx` first and depend on the ports in `domain/video`.
- **The domain is pure.** No `time.Now`, no unseeded randomness, no file or process access, and no output that depends on map iteration order. `timeline.PictureAt` returns the same Picture for the same input, always.
- **Errors.** A storyboard problem is a `storyboard.Problem` with a path such as `scenes[1].steps[2].focus[0]`, collected in `*storyboard.Invalid`. Wrap with `%w`. No panics on user input.
- **A subcommand** is one file in `cmd/reel` plus one line appended to `subcommands` in `main.go`. Flags use the standard `flag` package with `flag.ContinueOnError`.
- **No code comments.** Rationale goes in the PR body or an ADR.
- **Tests.** testify; one `TestXxx` per type or behaviour with `t.Run` subtests named as sentences ("an edge that skips a lane is rejected"). Domain tests use a fake `picture.Measurer`. A test that needs `ffmpeg` fails when it is missing; it never skips. Goldens live in `testdata/` and change only with `-update`, deliberately.
- **Gate before "done"**: `bin/verify`, or `/verify`.
