# Issue tracker: GitHub

Issues, specs and backlog for this repo live as GitHub issues on `pascalallen/reel`. Use the `gh` CLI for everything.

## Conventions

- **Create**: `gh issue create --title "..." --label needs-triage --body-file <file>`. A finding from a review says where it was found, the mechanism or "not investigated", and what it breaks in `REVIEW.md` if anything. A spec is an issue body with `## Scope` and `## Acceptance`.
- **Read**: `gh issue view <n> --comments`. The newest dated note on an issue is its state; read it before the body.
- **List**: `gh issue list --state open --json number,title,labels --jq '.[] | "\(.number) \(.title) \([.labels[].name]|join(","))"'`
- **Label**: `gh issue edit <n> --add-label ready-for-agent --remove-label needs-triage`
- **Epics**: label `epic`; the body is a checklist with one line per PR. Status lives there and in `docs/build-log.md`, never in `CLAUDE.md`.
- **Close**: a PR that says `Closes #<n>`, or `gh issue close <n> --reason "not planned" --comment "..."` with the reason.

## Delivery

Issue → branch `feature/<issue#>-<slug>` → PR from `.github/pull_request_template.md` that says `Closes #<issue#>` and ends `Part of #<epic>`. One checklist item per PR. Writers never merge; the hub session lands a reviewed PR through the land queue when the owner has granted merging for the round. Each merged PR adds one line under its epic in `docs/build-log.md`.

## Pull requests as a triage surface

**PRs as a request surface: no.**
