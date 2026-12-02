# Triage labels

| Role | Label | Meaning |
|---|---|---|
| needs-triage | `needs-triage` | New, or re-read and still waiting on a pick; the newest dated note says which |
| ready-for-agent | `ready-for-agent` | Fully specified; an agent can implement it unattended |

`epic` marks a tracking issue whose checklist carries the work. The repo has no `needs-info`, `ready-for-human` or `wontfix` label: an issue that waits on the owner keeps `needs-triage` with a note that names the pick, and one that will not be done is closed as not planned with the reason.
