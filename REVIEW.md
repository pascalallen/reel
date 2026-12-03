# Review invariants

What a reviewer checks in this repo. Each line names the failure it prevents. A change that can touch an invariant needs a test that fails without the guard.

## Layers

- The domain imports only the standard library and other domain packages; an adapter never imports another adapter. Prevents: a font or YAML type leaking into the Timeline, and adapters that cannot be swapped. Test: `internal/reel/architecture_test.go`.
- The Rasteriser draws only what the Picture says. Prevents: layout or Theme logic hiding in an adapter where the domain goldens cannot see it.

## Determinism

- `timeline.PictureAt(t)` is pure: no clock, no randomness, no map-order output. Prevents: goldens that flake and videos that differ between two renders of one Storyboard.
- Frames reach the Encoder in order, whatever the worker count. Prevents: a video whose motion jumps backwards under load. Test with the race detector and more workers than frames.
- The Soundtrack is a function of duration and seed only.
- The Rasteriser gives identical bytes for one Picture and one destination size, from any goroutine, and rejects a bad Picture before it touches the destination. Prevents: Frames that differ with the worker count, and a half-drawn Frame after an error. Test: `TestRasteriseDeterminism` under `-race`, `TestRasteriseErrors`.

## Storyboards (user input)

- Every problem has a path and reaches the user as `file:line:column` with the offending value; all problems are reported, not just the first. Prevents: an author fixing one typo per run.
- No Storyboard panics, hangs or exhausts memory: unknown keys, empty lists, a duplicate Node id, an Edge to a missing Node, an Edge that skips a Lane, a Chain of one in `edges`, a Step with no Caption, huge or deeply nested input. Prevents: a stack trace instead of an error.
- Limits are explicit (Scenes, Nodes per Lane, Lanes, Caption length) and a Storyboard that would not fit the canvas is rejected with the limit named. Prevents: text drawn outside the Frame or over another Node.
- `reel validate` lays the Storyboard out, so it never says valid for a Storyboard `render` refuses; a layout problem prints as `file: scene N (kind): message`, once per distinct line. Prevents: a green validate followed by a failed render, and a problem with no place. Test: `TestLayoutProblemsAreLocated`.

## Pictures

- Text stays inside the 96 px safe margin and inside its Node; a Caption is at most two lines. Prevents: clipped words at 1080p.
- An Arrow never passes through a Node and stops short of the one it points at.
- Both Themes meet WCAG AA: 4.5:1 for text, 3:1 for strokes and large text, including the dimmed state against the background where the text must stay legible. Test: the Theme contrast test.
- Every animation settles inside its Cue and the last 2.5 s of a video are one still Picture; Arrows that share a Node side get their own attachment points, and no two Arrows run along the same line. Prevents: a video that ends mid-motion and Arrows drawn over each other. Test: the `timeline` property tests.
- Arrows between two Lanes cross only when their Nodes swap order, and then once at a right angle; no Arrow runs on top of another, through a Node or through a label; every text element wraps by measured width and is refused only when it truly cannot fit, at a path the loader maps to a line. Prevents: tangled fan-outs, fake Edges between stacked Nodes, and legal Storyboards refused for the wrong reason. Test: `TestRoutingProperties`, `TestProblemPaths`, `TestCaptionWrapping`, `TestGroupLabels`.
- An arrowhead never touches a Group outline: where an Arrow enters a grouped Node the Group's padding holds the whole head, the gap and some clear space; a dimmed Arrow keeps 2:1 against the background in both Themes. Prevents: a head drawn on a dashed line and earlier Arrows that vanish. Test: `TestRoutingProperties`, the Theme contrast test.

## ffmpeg

- The command is an argument list, never a shell string; a path that starts with `-` or holds spaces or quotes is still one argument. Prevents: argument injection through a file name.
- MP4 is H.264, `yuv420p`, even dimensions, `+faststart`. Prevents: a file that will not play in QuickTime, Slack or a browser.
- On failure the error carries ffmpeg's stderr tail; a cancelled context stops the process; no process, pipe or temporary file is left behind on any path. Prevents: a silent zero-byte file and orphaned encoders.
- A missing `ffmpeg` is reported before any work, with the install command.
- The output file appears only by renaming a finished temporary file, so a failed or cancelled encode leaves an existing file untouched and no half-written one. Prevents: a good render replaced by a truncated one. Test: the Encoder failure and cancellation tests.

## Soundtrack

- The WAV has exactly `duration × sample rate` frames, a peak at or below −3 dBFS and no DC offset; it starts and ends in silence. Prevents: clipping, clicks, and audio that outlasts the video.
- The Soundtrack is generated bar by bar from the seed and the bar number, never from the duration, with memory that does not grow with the duration. Prevents: a seam where a loop restarts, a longer video whose opening sounds different from a shorter one, and a ten-minute Render that holds the whole track in memory. Test: the prefix, determinism and memory tests in `infrastructure/lofi` (allocation for 4 s stays within 256 KB of allocation for 1 s).

## Render

- Frames reach the Encoder strictly in order, a Picture equal to the previous one is rasterised once and written for every Frame it covers, and at most twice `Workers` Frame buffers exist. Prevents: scrambled video, doubled work on holds, and memory that grows with the video. Test: `TestRenderVideoHandler` ordering, held-picture and buffer-bound cases.
- An error or a cancelled context cancels the Encoder's context before the sink is closed, stops every worker, and removes the temporary Soundtrack file; no goroutine outlives `Handle`. Prevents: a half-written file renamed into place and orphaned workers. Test: the error, cancellation and goroutine cases.
- The generated Soundtrack is asked for exactly the rendered duration (Frames divided by the rate) and the seed; a music file is fitted, generated music is not; a GIF never has audio. Prevents: audio that outlasts or falls short of the video.
- `reel render` checks for ffmpeg before reading the Storyboard; a Storyboard problem with a line prints as `file:line:column`, one without prints as `file: message`; exit codes are 0, 1 for a failed run, 2 for usage. Test: `cmd/reel` render and still tests.

## Tests

- A test asserts what its name says: one that still passes with the guard removed is a defect.
- A golden changes only on purpose, and the PR says what changed on screen.
- A test that needs `ffmpeg` fails without it; it never skips.

## Open source hygiene

- Embedded fonts ship with their licence text. No bundled audio. No name of a private project, host or person in any tracked file.
