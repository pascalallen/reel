package command_handler_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
	"github.com/pascalallen/reel/internal/reel/domain/video"
)

const (
	frameWidth  = 64
	frameHeight = 36
	signature   = 8
)

type fakeSource struct {
	sb   storyboard.Storyboard
	err  error
	path string
}

func (f *fakeSource) Load(_ context.Context, path string) (storyboard.Storyboard, error) {
	f.path = path
	return f.sb, f.err
}

type fakeRasteriser struct {
	calls  atomic.Int64
	err    error
	failAt int64
	delay  bool
	mu     sync.Mutex
	dsts   map[*image.RGBA]bool
}

func (f *fakeRasteriser) Advance(_ picture.Font, _ float64, s string) float64 {
	return float64(len([]rune(s))) * 12
}

func (f *fakeRasteriser) Extents(_ picture.Font, _ float64) (float64, float64) {
	return 24, 6
}

func sign(p picture.Picture) [signature]byte {
	data, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	var out [signature]byte
	copy(out[:], sum[:])
	return out
}

func (f *fakeRasteriser) Rasterise(p picture.Picture, dst *image.RGBA) error {
	n := f.calls.Add(1)
	f.mu.Lock()
	if f.dsts == nil {
		f.dsts = map[*image.RGBA]bool{}
	}
	f.dsts[dst] = true
	f.mu.Unlock()
	if f.err != nil && (f.failAt == 0 || n == f.failAt) {
		return f.err
	}
	sig := sign(p)
	if f.delay {
		time.Sleep(time.Duration(sig[0]%4) * time.Millisecond)
	}
	for i := range dst.Pix {
		dst.Pix[i] = 0
	}
	copy(dst.Pix, sig[:])
	return nil
}

type fakeEncoder struct {
	mu        sync.Mutex
	spec      video.EncodeSpec
	opens     int
	openErr   error
	writeErr  error
	failAfter int
	closeErr  error
	sink      *fakeSink
	onWrite   func(n int)
	audioSeen bool
	audioSize int64
}

func (f *fakeEncoder) Open(ctx context.Context, spec video.EncodeSpec) (video.FrameSink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens++
	f.spec = spec
	if f.openErr != nil {
		return nil, f.openErr
	}
	if spec.Audio != "" {
		info, err := os.Stat(spec.Audio)
		f.audioSeen = err == nil
		if err == nil {
			f.audioSize = info.Size()
		}
	}
	f.sink = &fakeSink{enc: f, ctx: ctx}
	return f.sink, nil
}

type fakeSink struct {
	enc        *fakeEncoder
	ctx        context.Context
	frames     [][signature]byte
	closed     int
	closeAt    int
	ctxAtClose error
}

func (s *fakeSink) Write(frame *image.RGBA) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	var sig [signature]byte
	copy(sig[:], frame.Pix)
	s.frames = append(s.frames, sig)
	if s.enc.onWrite != nil {
		s.enc.onWrite(len(s.frames))
	}
	if s.enc.writeErr != nil && len(s.frames) > s.enc.failAfter {
		return s.enc.writeErr
	}
	return nil
}

func (s *fakeSink) Close() error {
	s.closed++
	s.closeAt = len(s.frames)
	s.ctxAtClose = s.ctx.Err()
	return s.enc.closeErr
}

type fakeSoundtrack struct {
	err      error
	duration time.Duration
	seed     int64
	calls    int
}

func (f *fakeSoundtrack) Write(_ context.Context, w io.Writer, d time.Duration, seed int64) error {
	f.calls++
	f.duration = d
	f.seed = seed
	if _, err := w.Write([]byte("RIFFfake")); err != nil {
		return err
	}
	return f.err
}

func scenes() storyboard.Storyboard {
	return storyboard.Storyboard{
		Video: "order service",
		Theme: storyboard.Ink,
		Scenes: []storyboard.Scene{
			{Kind: storyboard.Title, Heading: "Order service", Note: "How an order moves"},
			{Kind: storyboard.Points, Heading: "Why", Items: []string{"It is small", "It is tested"}},
			{Kind: storyboard.Outro, Heading: "Thanks"},
		},
	}
}

func expected(t *testing.T, sb storyboard.Storyboard, from time.Duration, fps int, frames int) [][signature]byte {
	t.Helper()
	tl, err := timeline.Compile(sb, &fakeRasteriser{})
	require.NoError(t, err)
	out := make([][signature]byte, frames)
	for i := range out {
		out[i] = sign(tl.PictureAt(from + time.Duration(i)*time.Second/time.Duration(fps)))
	}
	return out
}

func distinct(sigs [][signature]byte) int {
	n := 0
	for i, s := range sigs {
		if i == 0 || s != sigs[i-1] {
			n++
		}
	}
	return n
}

var errBoom = errors.New("boom")
