# Domain docs

How the engineering skills consume this repo's domain documentation.

## Before exploring, read these

- **`GLOSSARY.md`** (repo root): the language of the tool (Storyboard, Scene, Flow, Lane, Node, Edge, Chain, Step, Focus, Caption, Picture, Frame and the rest). Use its terms in code, issues, PRs and messages; never reintroduce an `_Avoid_` word.
- **`docs/adr/`**: ADR-0001 (layers, no bus), ADR-0002 (the Picture seam, the Rasteriser and the Encoder) and ADR-0003 (Captions and the generated Soundtrack).
- **`REVIEW.md`**: the invariants a change must keep, each with the failure it prevents.
- **`internal/reel/architecture_test.go`**: the layers and the edges allowed between them. There is one bounded context, so there is no `GLOSSARY-MAP.md`.

## Layout

```
/
├── GLOSSARY.md
├── REVIEW.md
├── docs/adr/NNNN-slug.md
└── internal/reel/architecture_test.go
```

## Writing

- New term resolved → `GLOSSARY.md` in the same PR. No implementation details in it.
- New decision that is hard to reverse, surprising, and a real trade-off → the next-numbered ADR, or an `Amended:` paragraph on the ADR that owns the decision when it only changes a number or adds a case. Superseding an ADR: a new ADR plus a line on the old one.
- A new Storyboard key or Scene kind → `GLOSSARY.md`, the README's reference table and the `storyboard` skill in the same PR.
