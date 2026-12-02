# Glossary

The language of `reel`. Use these terms in code, issues, PRs and messages.

## What the author writes

- **Storyboard**: the YAML file an author writes; an ordered list of Scenes plus a title and a Theme. _Avoid_: spec, script, config, deck.
- **Scene**: one idea, shown on its own. There are four kinds: Title scene, Flow, Points and Outro. _Avoid_: slide, page, frame.
- **Title scene**: a heading and an optional note that state what the viewer will learn.
- **Flow**: a Scene that teaches a process: Nodes in Lanes, joined by Edges, revealed Step by Step. _Avoid_: diagram, graph, chart.
- **Lane**: one horizontal row of Nodes in a Flow. _Avoid_: row, swimlane, track.
- **Node**: a labelled box in a Lane, with an id unique in its Flow. _Avoid_: box, block, component.
- **Edge**: a directed connection from one Node to another in the same or an adjacent Lane. _Avoid_: arrow (an Arrow is the drawn item), link, connector.
- **Chain**: Node ids joined by `>`, as in `a>b>c`. In `edges` it declares one Edge per pair; in a Step's `focus` it selects those Nodes and Edges. A single id is a Chain of one.
- **Group**: a labelled dashed outline around Nodes of one Flow, for a bounded context or a layer. _Avoid_: cluster, container, boundary.
- **Step**: one beat of a Flow: a Focus and a Caption. _Avoid_: stage, phase, keyframe.
- **Focus**: the Nodes and Edges a Step draws attention to. An element is hidden until a Step first focuses it and dimmed once Focus moves on. _Avoid_: highlight, selection.
- **Caption**: the sentence shown while a Step is in Focus (the `say` field). _Avoid_: subtitle, narration, label.
- **Hold**: extra time a Step stays on screen after its Caption has been read.
- **Points**: a Scene that lists a few short statements, revealed one at a time. _Avoid_: bullets, list.
- **Outro**: the closing Scene; its last Frame is held so the video ends on a readable still.
- **Theme**: a named palette, `ink` (dark) or `paper` (light). _Avoid_: skin, style, colour scheme.

## What reel makes of it

- **Timeline**: a Storyboard laid out and timed; it answers "what is on screen at time t".
- **Picture**: everything on screen at one instant, as a resolved list of rectangles, text and Arrows on a 1920×1080 canvas. _Avoid_: frame (a Frame is pixels), scene graph, canvas.
- **Arrow**: the drawn form of an Edge in a Picture.
- **Frame**: the pixels of one Picture. _Avoid_: image, bitmap.
- **Still**: one Frame saved as a PNG. _Avoid_: screenshot, thumbnail.
- **Render**: to turn a Storyboard into a video file. _Avoid_: export, build, compile.
- **Soundtrack**: the quiet generated music under a video, made from a seed. _Avoid_: music, audio, track, score.
- **Cue**: the stretch of a Timeline given to one Step, one Points Item, or a Scene without Steps; reading time and Hold are counted per Cue. _Avoid_: beat, segment, slot.

## Ports

- **Storyboard source**: reads a Storyboard from a file.
- **Measurer**: answers how wide a run of text is in a given font and size.
- **Rasteriser**: turns a Picture into a Frame.
- **Encoder**: turns Frames and an optional audio file into an MP4 or a GIF.
