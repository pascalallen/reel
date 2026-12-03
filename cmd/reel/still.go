package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/pascalallen/reel/internal/reel/application/query"
	"github.com/pascalallen/reel/internal/reel/application/query_handler"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const toTheEnd = time.Duration(math.MaxInt64)

func runStill(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("still", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: reel still <storyboard.yaml> [--at D] [-o frame.png] [--size 1080p|720p|540p]")
		fmt.Fprintln(stderr, "       reel still <storyboard.yaml> --each DIR [--size 1080p|720p|540p]")
	}
	at := flags.Duration("at", 0, "time of the Frame, such as 12s; the default is the end of the video")
	output := flags.String("o", "", "output file, .png")
	size := flags.String("size", "1080p", "frame size: "+sizeNames)
	each := flags.String("each", "", "write one PNG per Cue into this directory")
	positional, code := parseFlags(flags, args)
	if code != keepGoing {
		return code
	}
	if len(positional) != 1 {
		flags.Usage()
		return 2
	}
	file := positional[0]

	given := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { given[f.Name] = true })
	res, ok := sizes[*size]
	if !ok {
		return usageError(stderr, flags, "unknown size %q; use %s", *size, sizeNames)
	}
	if *at < 0 {
		return usageError(stderr, flags, "--at must not be negative")
	}
	if *each != "" && (given["at"] || given["o"]) {
		return usageError(stderr, flags, "--each cannot be combined with --at or -o")
	}

	svc, err := newServices()
	if err != nil {
		return reportFailure(stderr, file, err)
	}

	if *each != "" {
		handler := query_handler.RenderStillsHandler{Source: svc.source, Rasteriser: svc.rasteriser}
		stills, err := handler.Handle(ctx, query.RenderStills{Storyboard: file, Width: res.width, Height: res.height})
		if err != nil {
			return reportFailure(stderr, file, err)
		}
		if err := os.MkdirAll(*each, 0o755); err != nil {
			fmt.Fprintf(stderr, "reel: %v\n", err)
			return 1
		}
		pad := max(2, len(fmt.Sprint(len(stills))))
		for i, s := range stills {
			path := filepath.Join(*each, stillName(i+1, pad, s))
			if err := writePNG(path, s.Frame); err != nil {
				fmt.Fprintf(stderr, "reel: %v\n", err)
				return 1
			}
			fmt.Fprintln(stdout, path)
		}
		return 0
	}

	when := toTheEnd
	if given["at"] {
		when = *at
	}
	out := *output
	if out == "" {
		out = baseName(file) + ".png"
	}
	handler := query_handler.RenderStillHandler{Source: svc.source, Rasteriser: svc.rasteriser}
	frame, err := handler.Handle(ctx, query.RenderStill{Storyboard: file, At: when, Width: res.width, Height: res.height})
	if err != nil {
		return reportFailure(stderr, file, err)
	}
	if err := writePNG(out, frame); err != nil {
		fmt.Fprintf(stderr, "reel: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, out)
	return 0
}

func stillName(number int, pad int, s query_handler.Still) string {
	if s.Cue.Step < 0 {
		return fmt.Sprintf("%0*d-%s.png", pad, number, s.Kind)
	}
	part := "step"
	if s.Kind == storyboard.Points {
		part = "item"
	}
	return fmt.Sprintf("%0*d-%s-%s-%d.png", pad, number, s.Kind, part, s.Cue.Step+1)
}

func writePNG(path string, frame *image.RGBA) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".reel-*.png")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	tmp := file.Name()
	if err := png.Encode(file, frame); err != nil {
		_ = file.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
