package command_handler

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"reflect"
	"runtime"
	"sync"
	"time"

	"github.com/pascalallen/reel/internal/reel/application/command"
	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

type Rendered struct {
	Frames     int
	Rasterised int
	Duration   time.Duration
}

type RenderVideoHandler struct {
	Source     video.StoryboardSource
	Rasteriser video.Rasteriser
	Encoder    video.Encoder
	Soundtrack video.Soundtrack
	Workers    int
	Progress   func(done, total int)
}

type run struct {
	picture picture.Picture
	frames  int
	buffer  *image.RGBA
	done    chan struct{}
	err     error
}

func (h RenderVideoHandler) Handle(ctx context.Context, cmd command.RenderVideo) (Rendered, error) {
	if err := ctx.Err(); err != nil {
		return Rendered{}, fmt.Errorf("render: %w", err)
	}
	if cmd.Width <= 0 || cmd.Height <= 0 {
		return Rendered{}, fmt.Errorf("render: size %dx%d must be positive", cmd.Width, cmd.Height)
	}
	if cmd.FPS <= 0 {
		return Rendered{}, fmt.Errorf("render: frame rate %d must be positive", cmd.FPS)
	}
	switch cmd.Music {
	case command.MusicGenerated, command.MusicNone:
	case command.MusicFile:
		if cmd.MusicFile == "" && cmd.Format == video.MP4 {
			return Rendered{}, errors.New("render: a music file needs a path")
		}
	default:
		return Rendered{}, fmt.Errorf("render: unknown music mode %d", cmd.Music)
	}

	sb, err := h.Source.Load(ctx, cmd.Storyboard)
	if err != nil {
		return Rendered{}, fmt.Errorf("load storyboard: %w", err)
	}
	tl, err := timeline.Compile(sb, h.Rasteriser)
	if err != nil {
		return Rendered{}, fmt.Errorf("compile timeline: %w", err)
	}

	from := max(cmd.From, 0)
	to := tl.Duration()
	if cmd.To > 0 {
		to = min(cmd.To, to)
	}
	if from >= to {
		return Rendered{}, fmt.Errorf("render: the range %s to %s is empty; the video lasts %s", from, to, tl.Duration())
	}
	fps := time.Duration(cmd.FPS)
	total := int(((to-from)*fps + time.Second/2) / time.Second)
	if total < 1 {
		return Rendered{}, fmt.Errorf("render: the range %s to %s is shorter than one frame at %d fps", from, to, cmd.FPS)
	}
	length := time.Duration(total) * time.Second / fps

	spec := video.EncodeSpec{
		Path:     cmd.Output,
		Format:   cmd.Format,
		Width:    cmd.Width,
		Height:   cmd.Height,
		FPS:      cmd.FPS,
		Duration: length,
	}
	if cmd.Format == video.MP4 {
		switch cmd.Music {
		case command.MusicFile:
			spec.Audio = cmd.MusicFile
			spec.FitAudio = true
		case command.MusicGenerated:
			path, remove, err := h.soundtrack(ctx, length, cmd.Seed)
			if err != nil {
				return Rendered{}, err
			}
			defer remove()
			spec.Audio = path
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sink, err := h.Encoder.Open(ctx, spec)
	if err != nil {
		return Rendered{}, fmt.Errorf("open encoder: %w", err)
	}

	rasterised, err := h.pipeline(ctx, cancel, sink, tl, from, cmd, total)
	if err != nil {
		_ = sink.Close()
		return Rendered{}, err
	}
	if err := sink.Close(); err != nil {
		return Rendered{}, fmt.Errorf("finish encoding: %w", err)
	}
	return Rendered{Frames: total, Rasterised: rasterised, Duration: length}, nil
}

func (h RenderVideoHandler) soundtrack(ctx context.Context, length time.Duration, seed int64) (string, func(), error) {
	file, err := os.CreateTemp("", "reel-soundtrack-*.wav")
	if err != nil {
		return "", nil, fmt.Errorf("create soundtrack file: %w", err)
	}
	remove := func() { _ = os.Remove(file.Name()) }
	if err := h.Soundtrack.Write(ctx, file, length, seed); err != nil {
		_ = file.Close()
		remove()
		return "", nil, fmt.Errorf("generate soundtrack: %w", err)
	}
	if err := file.Close(); err != nil {
		remove()
		return "", nil, fmt.Errorf("write soundtrack file: %w", err)
	}
	return file.Name(), remove, nil
}

func (h RenderVideoHandler) pipeline(ctx context.Context, cancel context.CancelFunc, sink video.FrameSink, tl timeline.Timeline, from time.Duration, cmd command.RenderVideo, total int) (int, error) {
	workers := h.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	buffers := 2 * workers

	var (
		mu      sync.Mutex
		failure error
	)
	fail := func(err error) {
		mu.Lock()
		if failure == nil {
			failure = err
		}
		mu.Unlock()
		cancel()
	}
	stopped := func() error {
		mu.Lock()
		defer mu.Unlock()
		if failure != nil {
			return failure
		}
		return fmt.Errorf("render: %w", ctx.Err())
	}

	free := make(chan *image.RGBA, buffers)
	for range buffers {
		free <- image.NewRGBA(image.Rect(0, 0, cmd.Width, cmd.Height))
	}
	jobs := make(chan *run)
	ordered := make(chan *run, buffers)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range jobs {
				if err := h.Rasteriser.Rasterise(r.picture, r.buffer); err != nil {
					r.err = fmt.Errorf("rasterise frame: %w", err)
					fail(r.err)
				}
				close(r.done)
			}
		}()
	}

	rasterised := 0
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(ordered)
		defer close(jobs)
		fps := time.Duration(cmd.FPS)
		var pending *run
		emit := func() bool {
			select {
			case pending.buffer = <-free:
			case <-ctx.Done():
				return false
			}
			select {
			case jobs <- pending:
			case <-ctx.Done():
				return false
			}
			select {
			case ordered <- pending:
			case <-ctx.Done():
				return false
			}
			rasterised++
			return true
		}
		for i := 0; i < total; i++ {
			if ctx.Err() != nil {
				return
			}
			p := tl.PictureAt(from + time.Duration(i)*time.Second/fps)
			if pending != nil && reflect.DeepEqual(pending.picture, p) {
				pending.frames++
				continue
			}
			if pending != nil && !emit() {
				return
			}
			pending = &run{picture: p, frames: 1, done: make(chan struct{})}
		}
		if pending != nil {
			emit()
		}
	}()

	written := 0
	err := func() error {
		for {
			var r *run
			var ok bool
			select {
			case r, ok = <-ordered:
			case <-ctx.Done():
				return stopped()
			}
			if !ok {
				if ctx.Err() != nil {
					return stopped()
				}
				return nil
			}
			select {
			case <-r.done:
			case <-ctx.Done():
				return stopped()
			}
			if r.err != nil {
				return r.err
			}
			for range r.frames {
				if err := ctx.Err(); err != nil {
					return stopped()
				}
				if err := sink.Write(r.buffer); err != nil {
					err = fmt.Errorf("write frame: %w", err)
					fail(err)
					return err
				}
				written++
				if h.Progress != nil {
					h.Progress(written, total)
				}
			}
			free <- r.buffer
		}
	}()
	if err != nil {
		cancel()
	}
	wg.Wait()
	if err != nil {
		return 0, err
	}
	if written != total {
		return 0, fmt.Errorf("render: wrote %d of %d frames", written, total)
	}
	return rasterised, nil
}
