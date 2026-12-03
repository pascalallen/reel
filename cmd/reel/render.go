package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalallen/reel/internal/reel/application/command"
	"github.com/pascalallen/reel/internal/reel/application/command_handler"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

const maxFPS = 60

func runRender(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("render", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: reel render <storyboard.yaml> [-o out.mp4] [--size 1080p|720p|540p] [--fps N] [--from D] [--to D] [--music FILE | --no-music] [--seed N]")
	}
	output := flags.String("o", "", "output file, .mp4 or .gif")
	size := flags.String("size", "", "frame size: "+sizeNames)
	fps := flags.Int("fps", 0, "frames per second")
	from := flags.Duration("from", 0, "start of the range to render, such as 12s")
	to := flags.Duration("to", 0, "end of the range to render; zero means the end")
	music := flags.String("music", "", "an audio file to use instead of the generated Soundtrack")
	noMusic := flags.Bool("no-music", false, "render without audio")
	seed := flags.Int64("seed", 1, "seed of the generated Soundtrack")
	positional, code := parseFlags(flags, args)
	if code != keepGoing {
		return code
	}
	if len(positional) != 1 {
		flags.Usage()
		return 2
	}
	file := positional[0]

	out := *output
	if out == "" {
		out = baseName(file) + ".mp4"
	}
	var format video.Format
	switch strings.ToLower(filepath.Ext(out)) {
	case ".mp4":
		format = video.MP4
	case ".gif":
		format = video.GIF
	default:
		return usageError(stderr, flags, "the output %q must end in .mp4 or .gif", out)
	}
	if *music != "" && *noMusic {
		return usageError(stderr, flags, "--music and --no-music cannot be used together")
	}
	if *music != "" && format == video.GIF {
		return usageError(stderr, flags, "a GIF has no audio, so --music does not apply")
	}
	width, height, rate := 1920, 1080, 30
	if format == video.GIF {
		width, height, rate = 960, 540, 15
	}
	if *size != "" {
		r, ok := sizes[*size]
		if !ok {
			return usageError(stderr, flags, "unknown size %q; use %s", *size, sizeNames)
		}
		width, height = r.width, r.height
	}
	if *fps != 0 {
		if *fps < 1 || *fps > maxFPS {
			return usageError(stderr, flags, "--fps %d must be between 1 and %d", *fps, maxFPS)
		}
		rate = *fps
	}
	if *from < 0 || *to < 0 {
		return usageError(stderr, flags, "--from and --to must not be negative")
	}

	svc, err := newServices()
	if err != nil {
		return reportFailure(stderr, file, err)
	}
	if err := svc.encoder.Check(ctx); err != nil {
		fmt.Fprintf(stderr, "reel: %v\n", err)
		return 1
	}

	cmd := command.RenderVideo{
		Storyboard: file,
		Output:     out,
		Format:     format,
		Width:      width,
		Height:     height,
		FPS:        rate,
		From:       *from,
		To:         *to,
		Music:      command.MusicGenerated,
		MusicFile:  *music,
		Seed:       *seed,
	}
	switch {
	case *noMusic:
		cmd.Music = command.MusicNone
	case *music != "":
		cmd.Music = command.MusicFile
	}

	bar := newProgress(stderr)
	handler := command_handler.RenderVideoHandler{
		Source:     svc.source,
		Rasteriser: svc.rasteriser,
		Encoder:    svc.encoder,
		Soundtrack: svc.soundtrack,
		Progress:   bar.update,
	}
	rendered, err := handler.Handle(ctx, cmd)
	bar.finish()
	if err != nil {
		return reportFailure(stderr, file, err)
	}

	info, err := os.Stat(out)
	if err != nil {
		fmt.Fprintf(stderr, "reel: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: %d×%d, %d fps, %.1f s, %s\n", out, width, height, rate, rendered.Duration.Seconds(), fileSize(info.Size()))
	return 0
}

func fileSize(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1f KB", float64(n)/1_000)
	}
	return fmt.Sprintf("%d B", n)
}

type progress struct {
	w       io.Writer
	live    bool
	decile  int
	percent int
	shown   bool
}

func newProgress(w io.Writer) *progress {
	return &progress{w: w, live: isTerminal(w)}
}

func (p *progress) update(done, total int) {
	if total <= 0 {
		return
	}
	percent := done * 100 / total
	if p.live {
		if percent == p.percent && p.shown {
			return
		}
		p.percent = percent
		p.shown = true
		fmt.Fprintf(p.w, "\rrendering %3d%%", percent)
		return
	}
	for decile := percent / 10; p.decile < decile; {
		p.decile++
		fmt.Fprintf(p.w, "rendering %d%%\n", p.decile*10)
	}
}

func (p *progress) finish() {
	if p.live && p.shown {
		fmt.Fprint(p.w, "\r\x1b[2K")
	}
}
