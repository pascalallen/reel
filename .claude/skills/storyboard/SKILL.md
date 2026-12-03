---
name: storyboard
description: Make a short explainer video of the repository you are in with the reel command-line tool, by writing a YAML storyboard, checking it and rendering an MP4 or GIF. Use when the user asks for an explainer video, a teaching video, an onboarding video, a storyboard, or to "show how this project works".
---

# Make an explainer video with reel

The format, every limit and the common error messages are in `references/format.md`. Read it before writing the storyboard.

## 1. Check the tools

Run `reel version` and `ffmpeg -version`. If either is missing, tell the user and stop:

- reel: `go install github.com/pascalallen/reel/cmd/reel@latest` (needs Go).
- ffmpeg: `brew install ffmpeg` on macOS, `sudo apt-get install ffmpeg` on Debian or Ubuntu.

## 2. Learn the project from its own words

Read, in this order and only what exists: `CLAUDE.md` or `AGENTS.md`, `README.md`, a glossary (`GLOSSARY.md`, `CONTEXT.md`), the ADRs (`docs/adr/`). Then find the entry points (`main` packages, `cmd/`, routes, job handlers) and follow the one or two paths that are the product, end to end: one request or one job, from where it enters to where its result lands.

Use the project's own terms exactly, as the code and the glossary spell them. Write down the facts the video will claim and where you read each one.

## 3. Decide what the viewer will be able to do

Write one sentence: "After watching, a newcomer can ...". If the scope is unclear (which path, which audience), ask the user one question; otherwise go on.

## 4. Write the storyboard

Save it as `docs/explainer.yaml` unless the user names a path. Shape:

- A Title scene: the heading says what the viewer will be able to do.
- One Flow per core path, at most two. 4 to 6 Steps each.
- One Points scene: the rules a newcomer breaks (from `CLAUDE.md`, the ADRs or review notes).
- An Outro: what to read next, naming a real file or doc.

Rules:

- One idea per Scene.
- Nodes are things the reader will find in the code: a package, a handler, a table, a queue. Labels are the code's names.
- A Caption is one plain sentence under about 70 characters and says what the Focus shows.
- Aim for 60 to 90 seconds. A Step lasts about 0.8 s plus one second per 14 characters of Caption.
- Plain words. End on a Scene worth pausing on.
- Never put secrets, tokens, customer names, private hostnames or internal URLs in a storyboard.

## 5. Check, look, render

1. `reel validate <file>`. Fix every problem it prints (`file:line:column: message`) and run it again until it prints `valid`.
2. `reel still <file> --each <dir>` (a scratch directory, not the repository). Open every PNG. Fix anything cramped, unclear, wrongly focused or false, then repeat from 1.
3. `reel render <file> -o <name>.mp4`. For a README preview: `reel render <file> -o <name>.gif`.

## 6. Report

Give the user the output path and the duration `reel render` printed, then list each factual claim the video makes (one line per Step and Points item) with the file it came from, so they can check the facts before sharing it.
