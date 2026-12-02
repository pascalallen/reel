package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"sync"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/video"
)

var errClosed = errors.New("frame sink is closed")

type sink struct {
	mu       sync.Mutex
	ctx      context.Context
	spec     video.EncodeSpec
	stdin    io.WriteCloser
	tail     *tailBuffer
	kill     context.CancelFunc
	tmp      string
	path     string
	done     chan struct{}
	waitErr  error
	buf      []byte
	closed   bool
	failure  error
	closeErr error
}

func (s *sink) Write(frame *image.RGBA) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	if s.failure != nil {
		return s.failure
	}
	if err := s.ctx.Err(); err != nil {
		s.failure = fmt.Errorf("encode cancelled: %w", err)
		return s.failure
	}
	pixels, err := s.pixels(frame)
	if err != nil {
		return err
	}
	if _, err := s.stdin.Write(pixels); err != nil {
		s.failure = s.diagnose(err)
		return s.failure
	}
	return nil
}

func (s *sink) pixels(frame *image.RGBA) ([]byte, error) {
	if frame == nil {
		return nil, errors.New("frame is nil")
	}
	w, h := s.spec.Width, s.spec.Height
	r := frame.Rect
	if r.Dx() != w || r.Dy() != h {
		return nil, fmt.Errorf("frame is %dx%d, encoder expects %dx%d", r.Dx(), r.Dy(), w, h)
	}
	row := 4 * w
	if frame.Stride < row || (h-1)*frame.Stride+row > len(frame.Pix) {
		return nil, errors.New("frame pixel buffer is smaller than its size and stride")
	}
	if frame.Stride == row {
		return frame.Pix[:row*h], nil
	}
	if s.buf == nil {
		s.buf = make([]byte, row*h)
	}
	for y := 0; y < h; y++ {
		copy(s.buf[y*row:(y+1)*row], frame.Pix[y*frame.Stride:])
	}
	return s.buf, nil
}

func (s *sink) diagnose(writeErr error) error {
	timer := time.NewTimer(killDelay)
	defer timer.Stop()
	select {
	case <-s.done:
	case <-timer.C:
		s.kill()
		<-s.done
	}
	if err := s.exitError(); err != nil {
		return err
	}
	return fmt.Errorf("write frame to ffmpeg: %w", writeErr)
}

func (s *sink) exitError() error {
	if s.waitErr == nil {
		return nil
	}
	if err := s.ctx.Err(); err != nil {
		return fmt.Errorf("encode cancelled: %w", err)
	}
	return fmt.Errorf("ffmpeg failed: %w: %s", s.waitErr, s.tail.String())
}

func (s *sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	s.closeErr = s.finish()
	return s.closeErr
}

func (s *sink) finish() (err error) {
	defer s.kill()
	defer func() {
		if err != nil {
			_ = os.Remove(s.tmp)
		}
	}()
	_ = s.stdin.Close()
	<-s.done
	if s.failure != nil {
		return s.failure
	}
	if err := s.exitError(); err != nil {
		return err
	}
	info, statErr := os.Stat(s.tmp)
	if statErr != nil || info.Size() == 0 {
		return errors.New("ffmpeg wrote no output")
	}
	if err := os.Chmod(s.tmp, 0o644); err != nil {
		return fmt.Errorf("finish output: %w", err)
	}
	if err := os.Rename(s.tmp, s.path); err != nil {
		return fmt.Errorf("finish output: %w", err)
	}
	return nil
}
