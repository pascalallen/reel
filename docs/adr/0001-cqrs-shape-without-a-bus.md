# 0001. Hexagonal layers and the CQRS shape, without a bus or a DI container

Status: accepted

## Context

`reel` is a command-line tool with three use cases (render a video, render a Still, validate a Storyboard), one entry point, and no server, database, transaction or background work. The author's services use synchronous command, query and event buses, a generated DI container, an HTTP framework and Docker tooling. Those exist to give many handlers one transaction boundary, one place for cross-cutting behaviour and one wiring graph.

## Decision

Keep the layers and the shape; drop the machinery.

- `domain` is pure and imports only the standard library. The ports (`StoryboardSource`, `Rasteriser`, `Encoder`, `Soundtrack`) live in `domain/video`.
- `application` holds each use case as a value type in `command` or `query` and a handler struct with exported dependencies in `command_handler` or `query_handler`.
- `infrastructure` holds one adapter per port. An adapter never imports another adapter.
- `cmd/reel` parses flags, builds the adapters and the handlers by struct literal, and calls the handler directly. There is no bus, no DI container, no HTTP framework, no Docker wrapper scripts and no Makefile.

`internal/reel/architecture_test.go` enforces the import rules and fails on a package it cannot place.

## Consequences

- A reader follows a subcommand to its handler in one jump.
- There is nowhere to hang a cross-cutting concern. When one appears (timing every use case, a second entry point such as a server or a watch mode, or a domain event with more than one listener), introduce the bus interfaces and supersede this ADR.
- `ffmpeg` is the one thing a user installs; the binary checks for it at start.
