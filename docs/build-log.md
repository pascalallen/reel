# Build log

One line per merged PR under its epic: what landed; evidence; deviations.

## M1 A storyboard becomes a video (#1)

- bootstrap: layers, the frozen seams (`domain/picture`, `domain/video`, the `domain/storyboard` structs and limits), the architecture test, `bin/verify` run by CI, ADR-0001 to ADR-0003 and the repo setup; `bin/verify` green on an empty tree; committed straight to `main` before the first PR.
- #9 encoder: the ffmpeg Encoder (H.264 yuv420p faststart MP4 with AAC, two-pass palette GIF), written to a temporary file and renamed; ffprobe and decoded-Frame tests run in CI; one fix pass (empty fitted audio hang, a cut that deleted the output, loudness and fades untested).
- #11 raster: the tdewolff/canvas Rasteriser with embedded Inter and JetBrains Mono, 16 golden PNGs, 4.7 ms per 1080p Frame; one fix pass (arrowhead direction inside a rounded corner); deviation: `go 1.26.0` with `toolchain go1.26.11` so CI installs a patched Go.
- #14 lofi: the generated Soundtrack (72 BPM, ii-V-I-vi, streamed, same seed same bytes), about -21 LUFS; one fix pass (mono compatibility, level, a memory test, tests cut from 64 s to 12 s).
- #12 timeline: ink and paper Themes and the Timeline (`Compile`, a pure `PictureAt`, Cues) with measured wrapping and crossing-free routing; routing property test over 13,320 Flows; one fix pass by a fresh writer (120-rune Captions, fan-out crossings, problem paths); deviation: Dim is 0.42/0.52, not 30%, to keep 3:1 contrast.
- #10 validate: `Storyboard.Validate`, the YAML Source and `reel validate` with line and column; two fix passes, the second moving to goccy/go-yaml for token positions; known limit: an unclosed bracket is reported at the next token.
- #15 render: `RenderVideo` (ordered, bounded, parallel; identical Pictures drawn once), the still queries, `reel render` and `reel still`; review decoded Frames against stills at 1 and 16 workers, checked durations, memory and Ctrl-C; its two reporting defects went to #18.
- #17 docs: two examples guarded by `TestExamples`, the README followed from a clean clone, the preview GIF and the `storyboard` skill; deviation: the preview runs 42 s, not about 30 s.
- #18 polish: arrowheads 18x14 and clear of Group outlines, dimmed Arrows at 2:1 contrast, greedy full-width Points Items, layout problems that name their Scene, and `reel validate` laying the Storyboard out; found by rendering a real five-Scene Storyboard; not separately reviewed (hub looked at stills); deviation: the routing test's too-tall allowance went from 1% to 2%.
- wrap-up: the preview GIF rendered again after #18, and the README line on layout problems.
