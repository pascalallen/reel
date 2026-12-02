package lofi

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

const (
	sampleRate    = 48000
	channels      = 2
	bytesPerFrame = 4
	headerSize    = 44
	maxDuration   = 10 * time.Minute
)

type Soundtrack struct{}

func (Soundtrack) Write(ctx context.Context, w io.Writer, d time.Duration, seed int64) error {
	if d <= 0 {
		return fmt.Errorf("lofi: soundtrack duration %s is not positive", d)
	}
	if d > maxDuration {
		return fmt.Errorf("lofi: soundtrack duration %s is over %s", d, maxDuration)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	frames := frameCount(d)
	if _, err := w.Write(header(frames)); err != nil {
		return fmt.Errorf("lofi: write soundtrack header: %w", err)
	}
	s := newSynth(seed, frames)
	out := make([]byte, barFrames*bytesPerFrame)
	for bar, done := 0, 0; done < frames; bar++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		count := min(barFrames, frames-done)
		s.render(bar, out[:count*bytesPerFrame])
		if _, err := w.Write(out[:count*bytesPerFrame]); err != nil {
			return fmt.Errorf("lofi: write soundtrack samples: %w", err)
		}
		done += count
	}
	return nil
}

func frameCount(d time.Duration) int {
	return int((int64(d)*sampleRate + int64(time.Second)/2) / int64(time.Second))
}

func header(frames int) []byte {
	data := uint32(frames * bytesPerFrame)
	h := make([]byte, headerSize)
	copy(h[0:4], "RIFF")
	binary.LittleEndian.PutUint32(h[4:8], 36+data)
	copy(h[8:12], "WAVE")
	copy(h[12:16], "fmt ")
	binary.LittleEndian.PutUint32(h[16:20], 16)
	binary.LittleEndian.PutUint16(h[20:22], 1)
	binary.LittleEndian.PutUint16(h[22:24], channels)
	binary.LittleEndian.PutUint32(h[24:28], sampleRate)
	binary.LittleEndian.PutUint32(h[28:32], sampleRate*bytesPerFrame)
	binary.LittleEndian.PutUint16(h[32:34], bytesPerFrame)
	binary.LittleEndian.PutUint16(h[34:36], 16)
	copy(h[36:40], "data")
	binary.LittleEndian.PutUint32(h[40:44], data)
	return h
}
