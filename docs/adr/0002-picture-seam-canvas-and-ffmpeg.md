# 0002. A Picture as the seam; a Go vector library draws it and ffmpeg encodes it

Status: accepted

## Context

A video is a few thousand Frames. Something has to decide what is on screen at each instant, something has to draw it with good type and anti-aliasing, and something has to encode H.264 and GIF. The output must be the same for the same Storyboard so that it can be tested, and the tool must be simple to install and free to use in any company.

Alternatives considered:

- **A React or TypeScript video framework driven by a headless browser.** The best layout engine, but it needs Node and a browser download, browser rendering varies with fonts and GPU, and the leading framework's licence requires larger companies to pay, which would bind every user of this tool.
- **A Python animation library.** Built for mathematics; heavy to install (Cairo, Pango, optionally LaTeX) and awkward for boxes and arrows.
- **Diagram-as-code tools.** They produce a still or a web animation, not a timed video with Captions.
- **An older Go 2D library.** Simple, but unmaintained for years and without text shaping.
- **A pure-Go encoder.** There is no credible pure-Go H.264 encoder; GIF alone would be possible but worse.

## Decision

- The domain compiles a Storyboard into a Timeline once (`timeline.Compile`), and `timeline.PictureAt(t)` is a pure function that returns a `picture.Picture`: rectangles, text already wrapped into lines, and Arrows, with final positions on a 1920×1080 canvas and final colours with opacity folded into alpha.
- The domain measures text through the `picture.Measurer` interface. The Rasteriser implements it with the fonts it embeds, so layout and drawing agree and the domain imports no font library.
- The Rasteriser is `github.com/tdewolff/canvas` (MIT, actively maintained, real text shaping) with embedded open-licence fonts.
- The Encoder runs the system `ffmpeg` as a subprocess and pipes raw Frames to it.

## Consequences

- Almost all behaviour is tested without pixels: Picture goldens are compared structurally at the start, middle and end of each Step.
- Frame goldens are compared with a tolerance, because floating-point contraction differs between CPU architectures; encoded files are checked with `ffprobe` and a decoded Frame, never byte for byte, because encoders differ between ffmpeg versions.
- The canvas library has no tagged releases and one main maintainer. It sits behind the `Rasteriser` port: replacing it touches one package.
- Layout is ours to write. The Storyboard vocabulary is kept small (Lanes on a grid, Edges between the same or adjacent Lanes) so that layout stays a few hundred lines of pure code.
- Users install `ffmpeg`. `libx264` is GPL; it is run as a separate program, never linked.
- The canvas library brings an LGPL-2.1 text-processing module (`github.com/benoitkugler/textprocessing`) into the binary through its root package; it sits behind the `Rasteriser` port, and replacing it is tracked in issue #13.
