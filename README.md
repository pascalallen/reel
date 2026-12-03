# reel

[![CI](https://github.com/pascalallen/reel/actions/workflows/ci.yml/badge.svg)](https://github.com/pascalallen/reel/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Turn a small YAML storyboard into a short explainer video about your software project.

![A video made by reel that explains how reel works](docs/preview.gif)

The preview is `reel render examples/how-reel-works.yaml -o docs/preview.gif`, at the GIF defaults.

## Install

```sh
go install github.com/pascalallen/reel/cmd/reel@latest
```

reel runs `ffmpeg` and `ffprobe`, so install ffmpeg too: `brew install ffmpeg` on macOS, `sudo apt-get install ffmpeg` on Debian or Ubuntu.

## Three steps

1. Write a storyboard, `order.yaml`:

   ```yaml
   video: How an order is placed
   theme: ink
   scenes:
     - title: Place an order in three steps
       note: A short tour of the order service
     - flow: From cart to payment
       lanes:
         - [cart: Cart, checkout: Checkout, payment: Payment]
       edges: [cart>checkout>payment]
       steps:
         - focus: [cart>checkout]
           say: The shopper checks out the cart.
         - focus: [checkout>payment]
           say: Payment is taken before the order exists.
     - points: What to remember
       items:
         - Payment comes before the order exists.
     - outro: That is the whole path.
   ```

2. Check it:

   ```sh
   reel validate order.yaml
   ```

3. Render it:

   ```sh
   reel render order.yaml -o order.mp4
   ```

To check a storyboard quickly without rendering, write one PNG per Caption and look at them:

```sh
reel still order.yaml --each stills
```

More examples are in [`examples/`](examples).

## Storyboard reference

A storyboard is a YAML mapping. Unknown keys are rejected, and anchors, aliases and tags are not allowed. Text limits count characters.

### Top level

| Key | Meaning | Limit |
|---|---|---|
| `video` | Title of the video. Required. | 80 characters |
| `theme` | `ink` (dark) or `paper` (light). Optional, default `ink`. | |
| `scenes` | The Scenes, in order. Required. | 1 to 12 |

### Scenes

Each Scene is a mapping whose kind key holds its heading. Every heading is required and at most 60 characters.

| Kind | Keys | Shows | Limit |
|---|---|---|---|
| Title scene | `title`, `note` (optional) | A heading and a line under it: what the viewer will learn. | `note` 120 characters |
| Flow | `flow`, `lanes`, `groups`, `edges`, `steps` | Nodes in Lanes joined by Edges, revealed Step by Step. | see below |
| Points | `points`, `items` | A few short statements, revealed one at a time. | 1 to 5 items, 90 characters each |
| Outro | `outro`, `note` (optional) | The closing Scene; its last Frame is held. | `note` 120 characters |

### Flow

| Key | Meaning | Limit |
|---|---|---|
| `lanes` | A list of Lanes, top to bottom. A Lane is a list of Nodes, left to right, each written `id: Label`, as in `[cart: Cart, checkout: Checkout]`. An id starts with a lowercase letter, holds only lowercase letters, digits, `-` and `_`, and is unique in the Flow. | 1 to 3 Lanes, 1 to 6 Nodes per Lane, labels 24 characters |
| `edges` | A list of Chains: Node ids joined by `>`. `a>b>c` declares the Edges `a>b` and `b>c`. Optional. | at least two ids per Chain |
| `groups` | A list of `{label, nodes}`: a dashed outline around neighbouring Nodes of one Lane, for a bounded context or a layer. Optional. | 4 Groups, labels 28 characters, a Node in at most one Group |
| `steps` | The beats of the Flow. | 1 to 12 Steps |

### Step

| Key | Meaning | Limit |
|---|---|---|
| `focus` | What the Step draws attention to: a list of Chains, or one Chain. `a>b` focuses `a`, `b` and the Edge between them; `a` alone focuses one Node. | every Edge in a Chain must be declared in `edges` |
| `say` | The Caption shown during the Step. Required. | 120 characters, at most two lines on screen |
| `hold` | Extra time on screen after the Caption has been read, written `2s` or `1500ms`. Optional. | 0 to 10s |

### Rules an author trips on

- An Edge joins neighbouring Nodes in one Lane, or Nodes in adjacent Lanes. `a>c` with `b` between them, or an Edge from the first Lane to the third, is rejected.
- Only one direction can be drawn between two Nodes: `a>b` and `b>a` in one Flow is rejected.
- Every Node must be in some Step's `focus`: a Node that is never focused would never appear, so it is rejected.
- Focus on screen: a Node or Edge is hidden until a Step first focuses it, highlighted while focused, and dimmed once Focus moves on.
- How long a Step lasts: 0.8 s plus one second per 14 characters of its Caption, at least 2 s, then its `hold`. A Points item is timed the same way. A Title scene or an Outro lasts at least 3 s, counting its heading and note. The video ends on a 2.5 s still.
- Text within its character limit can still be too wide to draw; reel names the text and asks you to shorten it.

reel lists every problem it finds as `file:line:column: message` (a layout problem, such as text too wide to draw, has no line and reads `file: scene 3 (flow): message`), for example:

```text
order.yaml:6:10: the node "d" is never focused by a step, so it would never appear
order.yaml:8:13: the edge "a>c" skips a node; an edge joins neighbouring nodes in a lane
order.yaml:10:22: no edge goes from "b" to "c"
```

## Commands

`reel <command> [flags] <storyboard.yaml>`; flags may come before or after the file. Exit code 0 is success, 1 a failed run, 2 a usage error.

| Command | What it does |
|---|---|
| `reel validate <file>` | Checks a storyboard and lists every problem. |
| `reel still <file>` | Writes one Frame as a PNG. |
| `reel still <file> --each DIR` | Writes one PNG per Cue (a Title scene, Step, Points item or Outro) into `DIR`, named like `02-flow-step-1.png`. |
| `reel render <file>` | Renders an MP4 or a GIF. |
| `reel version` | Prints the version. |

`reel still` flags:

| Flag | Default | Meaning |
|---|---|---|
| `--at D` | the end of the video | Time of the Frame, such as `12s`. |
| `-o FILE` | `<storyboard name>.png` | Output PNG. |
| `--size` | `1080p` | `1080p`, `720p` or `540p`. |
| `--each DIR` | | One PNG per Cue; cannot be combined with `--at` or `-o`. |

`reel render` flags:

| Flag | Default | Meaning |
|---|---|---|
| `-o FILE` | `<storyboard name>.mp4` | Output; `.mp4` or `.gif` chooses the format. |
| `--size` | `1080p` for MP4, `540p` for GIF | `1080p`, `720p` or `540p`. |
| `--fps N` | 30 for MP4, 15 for GIF | 1 to 60. |
| `--from D`, `--to D` | the whole video | Render only a range, such as `--from 10s --to 20s`. |
| `--seed N` | `1` | Seed of the generated Soundtrack. |
| `--music FILE` | | Your own audio instead of the Soundtrack. MP4 only. |
| `--no-music` | | Render without audio. |

## Music

Every MP4 gets a quiet Soundtrack that reel generates itself, so no audio file or network is needed. It is made from a seed: the same storyboard and `--seed` always give the same music, and another seed gives another tune. `--music FILE` uses your own file instead, looped or trimmed to the video and faded; `--no-music` renders a silent video. A GIF never has sound.

## Writing a good explainer

1. One idea per Scene.
2. Open with what the viewer will be able to do after watching.
3. A Caption says what the Focus shows.
4. Keep it under about 90 seconds.
5. Plain words, and the names the code uses.
6. End on a Scene worth pausing on: what to read or run next.

## Use it from Claude Code

This repository ships a `storyboard` skill that teaches Claude Code to write, check and render an explainer for whatever repository it is in. From a clone of this repository, install it once:

```sh
cp -r .claude/skills/storyboard ~/.claude/skills/
```

Then, in any project, ask for "an explainer video of how this project handles a request". Claude reads the project, writes a storyboard, looks at the stills, renders the video and tells you what it claims so you can check the facts.

## How it works

- A storyboard is read and validated into plain domain types; every problem keeps its line.
- The domain lays it out once and times it into a Timeline; `PictureAt(t)` returns a Picture: every rectangle, line of text and Arrow on a 1920×1080 canvas.
- The Rasteriser draws each Picture into a Frame and knows nothing about Scenes; this Picture seam is where the tests look.
- ffmpeg encodes the Frames with the Soundtrack, which is generated in pure Go.
- The decisions and their trade-offs are in [`docs/adr/`](docs/adr).

## Development

```sh
bin/verify
```

It runs the same steps as CI and needs Go and ffmpeg.

## License

MIT, see [LICENSE](LICENSE). The embedded Inter and JetBrains Mono fonts are under the SIL Open Font License 1.1; their licence files are in [`internal/reel/infrastructure/raster/fonts/`](internal/reel/infrastructure/raster/fonts). The drawing library brings an LGPL-2.1 module into the binary; see [ADR-0002](docs/adr/0002-picture-seam-canvas-and-ffmpeg.md).
