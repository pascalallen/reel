# CLAUDE.md

## Project

`reel` is a command-line tool that turns a **Storyboard** (a small YAML file) into a short explainer video about a software project: on-screen **Captions**, a generated **Soundtrack**, MP4 or GIF out. Terms are in `GLOSSARY.md`; use them in code, messages and PRs.

Module `github.com/pascalallen/reel`, binary `cmd/reel`, code under `internal/reel/`. DDD, hexagonal architecture, the CQRS shape, SOLID. Decisions are in `docs/adr/`; milestones in `ROADMAP.md`; status only in the epic issues and `docs/build-log.md`, never here.

## Run

- `go run ./cmd/reel validate <storyboard.yaml>`, `... still <storyboard.yaml> --at 12s -o frame.png`, `... render <storyboard.yaml> -o out.mp4`.
- `ffmpeg` and `ffprobe` must be on `PATH` (`brew install ffmpeg`, `apt-get install ffmpeg`). Nothing else is installed: no Docker, no database, no network at run time.
- `bin/verify` is the whole gate; CI runs the same script. No Makefile.

## Architecture rules a newcomer breaks

- Layers (ADR-0001): `domain` is standard library only; `application` holds commands, queries and their handlers; each `infrastructure` adapter implements one port from `domain/video` and never imports another adapter; `cmd/reel` wires them by struct literal. No bus, no DI container. `internal/reel/architecture_test.go` enforces this and fails on an unplaced package.
- The seam (ADR-0002): `timeline.Compile` lays a Storyboard out once; `timeline.PictureAt(t)` is a pure function returning a `picture.Picture`, a resolved display list on a 1920×1080 canvas with final colours. The Rasteriser draws exactly what the Picture says and knows nothing about Scenes, Steps or Themes.
- Text is measured through `picture.Measurer`, which the Rasteriser implements with the embedded fonts. The domain never imports a font library.
- Determinism: the same Storyboard and seed give the same Pictures and the same Soundtrack samples. No clock, no unseeded randomness, no map-order output in the domain or the adapters.
- `ffmpeg` is a subprocess started with an argument list, never through a shell, and only `infrastructure/ffmpeg` starts it.
- A Storyboard problem carries a path; the user sees it as `file:line:column`. User input never panics.
- No code comments; rationale goes in the PR body or an ADR.

Area rules load from `.claude/rules/` when you touch those paths.

## Done means

- `bin/verify` is green, with the ffmpeg tests run.
- Every `REVIEW.md` invariant the change can touch has a test that fails without the guard.
- A change to what a frame looks like was looked at: stills from `reel still`, both Themes, at the start, middle and end of a Step.
- A change to the Soundtrack was listened to by a person.
- `go install ./cmd/reel` from a clean clone still renders `examples/how-reel-works.yaml`.

## Workflow

- GitHub issue → `feature/<issue#>-<slug>` → PR. One checklist item per PR, one or two plain commits, no `Co-Authored-By` trailer. PR body from `.github/pull_request_template.md`, ending `Part of #N` and the generated-with line.
- Each merged PR adds one line under its epic in `docs/build-log.md`. Follow-ups are filed as `needs-triage` issues.
- A new term goes in `GLOSSARY.md`, a new decision in `docs/adr/NNNN-slug.md`, a new invariant in `REVIEW.md`, in the same PR.

## Agents

- `reel-writer`: one item from a brief file, in its own worktree, test-first, opens the PR, never merges.
- `reel-reviewer`: read-only, refute-by-default, on every PR; checks `REVIEW.md`.
- Briefs, round state and land-queue output live in `.agents/` (ignored).
- The engineering skills (`domain-modeling`, `tdd`, `diagnosing-bugs`, `pr`) read `docs/agents/`: the issue tracker, the triage labels and where the domain docs are.
