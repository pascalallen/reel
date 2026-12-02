package ffmpeg_test

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/video"
	"github.com/pascalallen/reel/internal/reel/infrastructure/ffmpeg"
)

var _ video.Encoder = ffmpeg.Encoder{}

func TestCheck(t *testing.T) {
	t.Run("a present ffmpeg passes", func(t *testing.T) {
		requireTools(t)
		assert.NoError(t, ffmpeg.Encoder{}.Check(context.Background()))
	})
	t.Run("a missing binary is reported with how to install it", func(t *testing.T) {
		err := ffmpeg.Encoder{Binary: filepath.Join(t.TempDir(), "nope")}.Check(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "brew install ffmpeg")
		assert.Contains(t, err.Error(), "sudo apt-get install ffmpeg")
	})
	t.Run("a cancelled context is reported as cancellation, not as a missing binary", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := ffmpeg.Encoder{Binary: script(t, "exec sleep 30")}.Check(ctx)
		require.ErrorIs(t, err, context.Canceled)
		assert.NotContains(t, err.Error(), "brew")
	})
	t.Run("a binary that exits non-zero is an error with its output", func(t *testing.T) {
		bin := script(t, "echo broken build; exit 3")
		err := ffmpeg.Encoder{Binary: bin}.Check(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "broken build")
	})
}

func TestOpenValidation(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	bin := script(t, "touch "+marker+"; exit 1")
	dir := t.TempDir()
	audio := filepath.Join(dir, "a.wav")
	require.NoError(t, os.WriteFile(audio, []byte("x"), 0o644))

	valid := func() video.EncodeSpec {
		s := spec(filepath.Join(dir, "out.mp4"), video.MP4)
		return s
	}
	cases := []struct {
		name   string
		mutate func(s *video.EncodeSpec)
		want   string
	}{
		{"an unknown format is rejected", func(s *video.EncodeSpec) { s.Format = 0 }, "format"},
		{"a zero width is rejected", func(s *video.EncodeSpec) { s.Width = 0 }, "positive"},
		{"a negative height is rejected", func(s *video.EncodeSpec) { s.Height = -2 }, "positive"},
		{"an oversized width is rejected", func(s *video.EncodeSpec) { s.Width = 100000 }, "exceeds"},
		{"a frame with more pixels than 8K is rejected", func(s *video.EncodeSpec) { s.Width, s.Height = 7680, 7680 }, "exceeds"},
		{"an odd MP4 width is rejected", func(s *video.EncodeSpec) { s.Width = 321 }, "even"},
		{"an odd MP4 height is rejected", func(s *video.EncodeSpec) { s.Height = 181 }, "even"},
		{"a frame rate of zero is rejected", func(s *video.EncodeSpec) { s.FPS = 0 }, "frame rate"},
		{"a frame rate above 60 is rejected", func(s *video.EncodeSpec) { s.FPS = 61 }, "frame rate"},
		{"a zero duration is rejected", func(s *video.EncodeSpec) { s.Duration = 0 }, "duration"},
		{"an empty path is rejected", func(s *video.EncodeSpec) { s.Path = "" }, "path"},
		{"a path in a missing directory is rejected", func(s *video.EncodeSpec) {
			s.Path = filepath.Join(dir, "missing", "out.mp4")
		}, "directory"},
		{"a missing audio file is rejected", func(s *video.EncodeSpec) { s.Audio = filepath.Join(dir, "none.wav") }, "audio"},
		{"an audio path that is a directory is rejected", func(s *video.EncodeSpec) { s.Audio = dir }, "audio"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := valid()
			c.mutate(&s)
			sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), s)
			require.Error(t, err)
			assert.Nil(t, sink)
			assert.Contains(t, err.Error(), c.want)
			assert.NoFileExists(t, marker)
			assert.Equal(t, []string{"a.wav"}, entries(t, dir))
		})
	}

	t.Run("an odd GIF size is accepted by validation", func(t *testing.T) {
		s := valid()
		s.Format = video.GIF
		s.Path = filepath.Join(dir, "out.gif")
		s.Width = 321
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), s)
		require.NoError(t, err)
		_ = sink.Close()
	})
	t.Run("an audio file that is missing is ignored for a GIF", func(t *testing.T) {
		s := valid()
		s.Format = video.GIF
		s.Path = filepath.Join(dir, "out2.gif")
		s.Audio = filepath.Join(dir, "none.wav")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), s)
		require.NoError(t, err)
		_ = sink.Close()
	})
	t.Run("a cancelled context is rejected before anything starts", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := ffmpeg.Encoder{Binary: bin}.Open(ctx, valid())
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestEncodeMP4(t *testing.T) {
	requireTools(t)
	path := filepath.Join(t.TempDir(), "out.mp4")
	encode(t, spec(path, video.MP4), testFrame, frames)

	t.Run("the file is H.264 yuv420p at the requested size and rate", func(t *testing.T) {
		v := probe(t, path).stream(t, "video")
		assert.Equal(t, "h264", v.CodecName)
		assert.Equal(t, "yuv420p", v.PixFmt)
		assert.Equal(t, width, v.Width)
		assert.Equal(t, height, v.Height)
		assert.Equal(t, "30/1", v.RFrameRate)
		assert.Equal(t, "60", v.Frames)
		assert.InDelta(t, 2.0, v.seconds(t), 1.0/fps)
	})
	t.Run("there is no audio stream", func(t *testing.T) {
		for _, s := range probe(t, path).Streams {
			assert.NotEqual(t, "audio", s.CodecType)
		}
	})
	t.Run("the index comes before the media data", func(t *testing.T) {
		atoms := topLevelAtoms(t, path)
		assert.Less(t, indexOf(atoms, "moov"), indexOf(atoms, "mdat"), "atoms: %v", atoms)
		assert.GreaterOrEqual(t, indexOf(atoms, "moov"), 0)
	})
	t.Run("a decoded frame matches the frame that was sent", func(t *testing.T) {
		got := decodeFrame(t, path, 30)
		assert.Greater(t, psnr(testFrame(30).Pix, got), 35.0)
	})
	t.Run("the temporary file is gone", func(t *testing.T) {
		assert.Equal(t, []string{"out.mp4"}, entries(t, filepath.Dir(path)))
	})
}

func indexOf(list []string, name string) int {
	for i, n := range list {
		if n == name {
			return i
		}
	}
	return -1
}

func TestEncodeMP4WithAudio(t *testing.T) {
	requireTools(t)
	dir := t.TempDir()

	t.Run("audio used as it is is cut to the video duration", func(t *testing.T) {
		wav := filepath.Join(dir, "long.wav")
		writeWAV(t, wav, 5)
		s := spec(filepath.Join(dir, "plain.mp4"), video.MP4)
		s.Audio = wav
		encode(t, s, testFrame, frames)
		p := probe(t, s.Path)
		a := p.stream(t, "audio")
		assert.Equal(t, "aac", a.CodecName)
		assert.InDelta(t, 2.0, a.seconds(t), 0.1)
		assert.InDelta(t, 2.0, p.stream(t, "video").seconds(t), 0.1)
	})
	t.Run("a short fitted audio file is looped to the video duration", func(t *testing.T) {
		wav := filepath.Join(dir, "short.wav")
		writeWAV(t, wav, 0.5)
		s := spec(filepath.Join(dir, "fit.mp4"), video.MP4)
		s.Audio = wav
		s.FitAudio = true
		encode(t, s, testFrame, frames)
		a := probe(t, s.Path).stream(t, "audio")
		assert.Equal(t, "aac", a.CodecName)
		assert.InDelta(t, 2.0, a.seconds(t), 0.1)
	})
	t.Run("a short audio file that is not fitted is not looped", func(t *testing.T) {
		wav := filepath.Join(dir, "short2.wav")
		writeWAV(t, wav, 0.5)
		s := spec(filepath.Join(dir, "nofit.mp4"), video.MP4)
		s.Audio = wav
		encode(t, s, testFrame, frames)
		a := probe(t, s.Path).stream(t, "audio")
		assert.Less(t, a.seconds(t), 1.0)
	})
	t.Run("a long fitted audio file is cut and faded out", func(t *testing.T) {
		wav := filepath.Join(dir, "long2.wav")
		writeWAV(t, wav, 5)
		s := spec(filepath.Join(dir, "fitlong.mp4"), video.MP4)
		s.Audio = wav
		s.FitAudio = true
		encode(t, s, testFrame, frames)
		assert.InDelta(t, 2.0, probe(t, s.Path).stream(t, "audio").seconds(t), 0.1)
		assert.Less(t, meanVolume(t, s.Path, 1.85), meanVolume(t, s.Path, 0.9)-6)
	})
}

func TestAudioThatCannotBeUsed(t *testing.T) {
	requireTools(t)
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.wav")
	writeSamples(t, empty, 0)
	text := filepath.Join(dir, "text.wav")
	require.NoError(t, os.WriteFile(text, []byte("this is not audio at all, just words\n"), 0o644))
	silentVideo := filepath.Join(dir, "video.mp4")
	require.NoError(t, exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=1",
		"-an", "-y", silentVideo).Run())
	tiny := filepath.Join(dir, "tiny.wav")
	writeSamples(t, tiny, 5)

	for _, fit := range []bool{false, true} {
		suffix := " without FitAudio"
		if fit {
			suffix = " with FitAudio"
		}
		for name, path := range map[string]string{"a WAV with no samples": empty, "a text file": text, "a file with only a video stream": silentVideo} {
			t.Run(name+" is refused before any encode starts"+suffix, func(t *testing.T) {
				out := filepath.Join(dir, "refused.mp4")
				s := spec(out, video.MP4)
				s.Audio = path
				s.FitAudio = fit
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				sink, err := ffmpeg.Encoder{}.Open(ctx, s)
				require.Error(t, err)
				assert.Nil(t, sink)
				assert.Contains(t, err.Error(), "audio")
				assert.NoError(t, ctx.Err())
				assert.NotContains(t, entries(t, dir), "refused.mp4")
			})
		}
		t.Run("a WAV of five samples encodes and finishes"+suffix, func(t *testing.T) {
			s := spec(filepath.Join(dir, "tiny.mp4"), video.MP4)
			s.Audio = tiny
			s.FitAudio = fit
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			sink, err := ffmpeg.Encoder{}.Open(ctx, s)
			require.NoError(t, err)
			for i := 0; i < frames; i++ {
				require.NoError(t, sink.Write(testFrame(i)))
			}
			require.NoError(t, sink.Close())
			assert.Equal(t, "60", probe(t, s.Path).stream(t, "video").Frames)
		})
	}
	t.Run("an audio probe that runs too long is reported", func(t *testing.T) {
		restore := ffmpeg.SetProbeTimeout(300 * time.Millisecond)
		defer restore()
		bin := script(t, "exec sleep 30")
		s := spec(filepath.Join(dir, "slow.mp4"), video.MP4)
		s.Audio = tiny
		start := time.Now()
		_, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), s)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "longer than")
		assert.Less(t, time.Since(start), 5*time.Second)
	})
}

func TestFramesWrittenSetTheVideo(t *testing.T) {
	requireTools(t)
	dir := t.TempDir()
	wav := filepath.Join(dir, "long.wav")
	writeWAV(t, wav, 5)
	short := filepath.Join(dir, "short.wav")
	writeWAV(t, short, 0.5)
	for _, n := range []int{55, 60, 61, 90} {
		for _, c := range []struct {
			name  string
			audio string
			fit   bool
		}{{"no audio", "", false}, {"audio used as it is", wav, false}, {"fitted audio", short, true}} {
			t.Run(fmt.Sprintf("%d frames with %s give a video of exactly those frames", n, c.name), func(t *testing.T) {
				s := spec(filepath.Join(t.TempDir(), "o.mp4"), video.MP4)
				s.Audio = c.audio
				s.FitAudio = c.fit
				encode(t, s, func(i int) *image.RGBA { return testFrame(i % frames) }, n)
				p := probe(t, s.Path)
				assert.Equal(t, strconv.Itoa(n), p.stream(t, "video").Frames)
				if c.audio != "" {
					assert.InDelta(t, 2.0, p.stream(t, "audio").seconds(t), 0.1)
				}
			})
		}
	}
}

func TestFittedAudioLevels(t *testing.T) {
	requireTools(t)
	dir := t.TempDir()
	wav := filepath.Join(dir, "loud.wav")
	writeWAV(t, wav, 3)
	source := rmsDB(decodePCM(t, wav), 0.5, 2.5)

	s := spec(filepath.Join(dir, "fit.mp4"), video.MP4)
	s.Duration = 8 * time.Second
	s.Audio = wav
	s.FitAudio = true
	encode(t, s, func(i int) *image.RGBA { return testFrame(i % frames) }, 8*fps)
	pcm := decodePCM(t, s.Path)
	body := rmsDB(pcm, 3.0, 4.0)
	t.Logf("source %.1f dB, opening %.1f, 0.75s %.1f, body %.1f, ending %.1f", source, rmsDB(pcm, 0, 0.1), rmsDB(pcm, 0.7, 0.8), body, rmsDB(pcm, 7.9, 8.0))

	t.Run("the body is at background level, well below a loud source", func(t *testing.T) {
		assert.Less(t, body, source-8)
		assert.Greater(t, body, -36.0)
		assert.Less(t, body, -20.0)
	})
	t.Run("the opening is near silence and rises", func(t *testing.T) {
		opening := rmsDB(pcm, 0, 0.1)
		middle := rmsDB(pcm, 0.7, 0.8)
		assert.Less(t, opening, body-20)
		assert.Greater(t, middle, opening+6)
		assert.Less(t, middle, body)
	})
	t.Run("the ending falls to near silence", func(t *testing.T) {
		assert.Less(t, rmsDB(pcm, 7.9, 8.0), body-20)
		assert.Greater(t, rmsDB(pcm, 6.0, 6.2), rmsDB(pcm, 7.5, 7.7))
	})
	t.Run("the track lasts the video duration", func(t *testing.T) {
		assert.InDelta(t, 8.0, probe(t, s.Path).stream(t, "audio").seconds(t), 0.1)
	})
}

func TestEncodeGIF(t *testing.T) {
	requireTools(t)
	path := filepath.Join(t.TempDir(), "out.gif")
	s := spec(path, video.GIF)
	encode(t, s, testFrame, frames)

	t.Run("the file is a GIF of the requested size with every frame", func(t *testing.T) {
		v := probe(t, path).stream(t, "video")
		assert.Equal(t, "gif", v.CodecName)
		assert.Equal(t, width, v.Width)
		assert.Equal(t, height, v.Height)
		assert.Equal(t, "60", v.Frames)
	})
	t.Run("it loops forever", func(t *testing.T) {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		i := strings.Index(string(data), "NETSCAPE2.0")
		require.GreaterOrEqual(t, i, 0)
		ext := data[i+len("NETSCAPE2.0"):]
		assert.Equal(t, []byte{3, 1, 0, 0, 0}, ext[:5])
	})
	t.Run("audio is ignored", func(t *testing.T) {
		wav := filepath.Join(t.TempDir(), "a.wav")
		writeWAV(t, wav, 1)
		withAudio := s
		withAudio.Path = filepath.Join(t.TempDir(), "audio.gif")
		withAudio.Audio = wav
		encode(t, withAudio, testFrame, 10)
		assert.Equal(t, "gif", probe(t, withAudio.Path).stream(t, "video").CodecName)
	})
	t.Run("the encoder does not change the frame rate", func(t *testing.T) {
		slow := spec(filepath.Join(t.TempDir(), "slow.gif"), video.GIF)
		slow.FPS = 15
		encode(t, slow, testFrame, 30)
		assert.Equal(t, "30", probe(t, slow.Path).stream(t, "video").Frames)
	})
}

func TestAwkwardPaths(t *testing.T) {
	requireTools(t)
	names := []string{"-out", "my file's \"clip\" 100%d"}
	for _, base := range names {
		t.Run("an output and audio file named "+base+" are single files", func(t *testing.T) {
			dir := t.TempDir()
			wav := filepath.Join(dir, base+".wav")
			writeWAV(t, wav, 1)
			s := spec(filepath.Join(dir, base+".mp4"), video.MP4)
			s.Audio = wav
			encode(t, s, testFrame, frames)
			assert.ElementsMatch(t, []string{base + ".mp4", base + ".wav"}, entries(t, dir))
			assert.Equal(t, "aac", probe(t, s.Path).stream(t, "audio").CodecName)
		})
		t.Run("a relative audio path starting with a dash is one file "+base, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			writeWAV(t, base+"-a.wav", 1)
			s := spec(base+"-v.mp4", video.MP4)
			s.Audio = base + "-a.wav"
			encode(t, s, testFrame, frames)
			assert.Equal(t, "aac", probe(t, s.Path).stream(t, "audio").CodecName)
		})
		t.Run("a relative path starting with a dash is one file "+base, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			s := spec(base+".gif", video.GIF)
			encode(t, s, testFrame, 10)
			assert.Equal(t, []string{base + ".gif"}, entries(t, dir))
		})
	}
	t.Run("a directory starting with a dash is one directory", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "-dir")
		require.NoError(t, os.Mkdir(dir, 0o755))
		encode(t, spec(filepath.Join(dir, "out.gif"), video.GIF), testFrame, 10)
		assert.Equal(t, []string{"out.gif"}, entries(t, dir))
	})
}

func TestFailures(t *testing.T) {
	t.Run("a missing binary fails Open with the install hint", func(t *testing.T) {
		dir := t.TempDir()
		_, err := ffmpeg.Encoder{Binary: filepath.Join(dir, "nope")}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "brew install ffmpeg")
		assert.Empty(t, entries(t, dir))
	})
	t.Run("a process that dies reports its stderr and leaves nothing behind", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "echo 'boom: encoder exploded' >&2; exit 1")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		var writeErr error
		for i := 0; i < 200 && writeErr == nil; i++ {
			writeErr = sink.Write(testFrame(i % frames))
		}
		closeErr := sink.Close()
		require.Error(t, closeErr)
		assert.Contains(t, closeErr.Error(), "boom: encoder exploded")
		require.Error(t, writeErr)
		assert.Contains(t, writeErr.Error(), "boom: encoder exploded")
		assert.Empty(t, entries(t, dir))
	})
	t.Run("only the last 2 kB of stderr is carried", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "head -c 10000 /dev/zero | tr '\\0' 'a' >&2; echo; echo 'final words' >&2; exit 1")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		closeErr := sink.Close()
		require.Error(t, closeErr)
		assert.Contains(t, closeErr.Error(), "final words")
		assert.Less(t, len(closeErr.Error()), 2300)
	})
	t.Run("a process that exits zero without output is an error", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "cat >/dev/null; exit 0")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		require.NoError(t, sink.Write(testFrame(0)))
		err = sink.Close()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no output")
		assert.Empty(t, entries(t, dir))
	})
	t.Run("an existing output is unchanged after a failed encode", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "o.mp4")
		require.NoError(t, os.WriteFile(out, []byte("precious"), 0o644))
		bin := script(t, "echo bad >&2; exit 1")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(out, video.MP4))
		require.NoError(t, err)
		require.Error(t, sink.Close())
		data, err := os.ReadFile(out)
		require.NoError(t, err)
		assert.Equal(t, "precious", string(data))
		assert.Equal(t, []string{"o.mp4"}, entries(t, dir))
	})
	t.Run("an existing output is replaced after a successful encode", func(t *testing.T) {
		requireTools(t)
		dir := t.TempDir()
		out := filepath.Join(dir, "o.gif")
		require.NoError(t, os.WriteFile(out, []byte("old"), 0o644))
		encode(t, spec(out, video.GIF), testFrame, 5)
		assert.Equal(t, "gif", probe(t, out).stream(t, "video").CodecName)
	})
}

func TestCancellation(t *testing.T) {
	requireTools(t)
	t.Run("cancelling mid-stream stops ffmpeg and leaves nothing behind", func(t *testing.T) {
		dir := t.TempDir()
		pidFile := filepath.Join(t.TempDir(), "pid")
		real, err := exec.LookPath("ffmpeg")
		require.NoError(t, err)
		bin := script(t, "echo $$ > "+pidFile+"\nexec "+real+" \"$@\"")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(ctx, spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		for i := 0; i < 10; i++ {
			require.NoError(t, sink.Write(testFrame(i)))
		}
		cancel()
		start := time.Now()
		writeErr := sink.Write(testFrame(11))
		closeErr := sink.Close()
		assert.Less(t, time.Since(start), 2*time.Second)
		require.Error(t, writeErr)
		assert.ErrorIs(t, writeErr, context.Canceled)
		require.Error(t, closeErr)
		assert.ErrorIs(t, closeErr, context.Canceled)
		assertGone(t, pidFile)
		assert.Empty(t, entries(t, dir))
	})
	t.Run("cancelling while a write is blocked unblocks it", func(t *testing.T) {
		dir := t.TempDir()
		pidFile := filepath.Join(t.TempDir(), "pid")
		bin := script(t, "echo $$ > "+pidFile+"\nexec sleep 30")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(ctx, spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		time.AfterFunc(300*time.Millisecond, cancel)
		start := time.Now()
		var writeErr error
		for i := 0; i < 1000 && writeErr == nil; i++ {
			writeErr = sink.Write(testFrame(i % frames))
		}
		closeErr := sink.Close()
		assert.Less(t, time.Since(start), 2*time.Second)
		require.Error(t, writeErr)
		assert.ErrorIs(t, writeErr, context.Canceled)
		assert.ErrorIs(t, closeErr, context.Canceled)
		assertGone(t, pidFile)
		assert.Empty(t, entries(t, dir))
	})
	t.Run("a cancelled encode that is never closed still removes its temporary file", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "exec sleep 30")
		ctx, cancel := context.WithCancel(context.Background())
		_, err := ffmpeg.Encoder{Binary: bin}.Open(ctx, spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		assert.Len(t, entries(t, dir), 1)
		cancel()
		assert.Eventually(t, func() bool { return len(entries(t, dir)) == 0 }, 2*time.Second, 20*time.Millisecond)
	})
	t.Run("Close with a cancelled context and no write reports the cancellation", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "exec sleep 30")
		ctx, cancel := context.WithCancel(context.Background())
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(ctx, spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		cancel()
		assert.ErrorIs(t, sink.Close(), context.Canceled)
		assert.Empty(t, entries(t, dir))
	})
}

func assertGone(t *testing.T, pidFile string) {
	t.Helper()
	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid := 0
	for _, c := range strings.TrimSpace(string(data)) {
		pid = pid*10 + int(c-'0')
	}
	require.Positive(t, pid)
	assert.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "process %d still exists", pid)
}

func TestFrames(t *testing.T) {
	requireTools(t)
	open := func(t *testing.T, format video.Format, name string) (video.FrameSink, string) {
		dir := t.TempDir()
		s := spec(filepath.Join(dir, name), format)
		s.Duration = time.Second
		sink, err := ffmpeg.Encoder{}.Open(context.Background(), s)
		require.NoError(t, err)
		return sink, s.Path
	}

	t.Run("a nil frame is rejected and the sink stays usable", func(t *testing.T) {
		sink, path := open(t, video.GIF, "o.gif")
		assert.Error(t, sink.Write(nil))
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
		assert.FileExists(t, path)
	})
	t.Run("a frame of the wrong size is rejected", func(t *testing.T) {
		sink, _ := open(t, video.GIF, "o.gif")
		err := sink.Write(image.NewRGBA(image.Rect(0, 0, width, height+2)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expects")
		err = sink.Write(image.NewRGBA(image.Rect(0, 0, width+2, height)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expects")
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
	})
	t.Run("a frame with a short pixel buffer is rejected", func(t *testing.T) {
		sink, _ := open(t, video.GIF, "o.gif")
		bad := &image.RGBA{Pix: make([]byte, 100), Stride: 4 * width, Rect: image.Rect(0, 0, width, height)}
		assert.Error(t, sink.Write(bad))
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
	})
	t.Run("a frame with a stride narrower than its rows is rejected", func(t *testing.T) {
		sink, _ := open(t, video.GIF, "o.gif")
		bad := &image.RGBA{Pix: make([]byte, 4*width*height), Stride: 4*width - 4, Rect: image.Rect(0, 0, width, height)}
		assert.Error(t, sink.Write(bad))
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
	})
	t.Run("a frame with a wider stride is encoded without its padding", func(t *testing.T) {
		sink, path := open(t, video.MP4, "o.mp4")
		src := testFrame(30)
		wide := &image.RGBA{Pix: make([]byte, (4*width+64)*height), Stride: 4*width + 64, Rect: src.Rect}
		for i := range wide.Pix {
			wide.Pix[i] = 0xFF
		}
		for y := 0; y < height; y++ {
			copy(wide.Pix[y*wide.Stride:], src.Pix[y*src.Stride:(y+1)*src.Stride])
		}
		for i := 0; i < 5; i++ {
			require.NoError(t, sink.Write(wide))
		}
		require.NoError(t, sink.Close())
		assert.Greater(t, psnr(src.Pix, decodeFrame(t, path, 2)), 35.0)
	})
	t.Run("a sub-image is encoded from its own origin", func(t *testing.T) {
		sink, path := open(t, video.MP4, "o.mp4")
		src := testFrame(30)
		canvas := image.NewRGBA(image.Rect(0, 0, width+30, height+20))
		for i := range canvas.Pix {
			canvas.Pix[i] = 0x80
		}
		origin := image.Pt(17, 9)
		for y := 0; y < height; y++ {
			copy(canvas.Pix[canvas.PixOffset(origin.X, origin.Y+y):], src.Pix[y*src.Stride:(y+1)*src.Stride])
		}
		sub := canvas.SubImage(image.Rectangle{Min: origin, Max: origin.Add(image.Pt(width, height))}).(*image.RGBA)
		for i := 0; i < 5; i++ {
			require.NoError(t, sink.Write(sub))
		}
		require.NoError(t, sink.Close())
		assert.Greater(t, psnr(src.Pix, decodeFrame(t, path, 2)), 35.0)
	})
	t.Run("Close twice is safe and returns the same result", func(t *testing.T) {
		sink, path := open(t, video.GIF, "o.gif")
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
		require.NoError(t, sink.Close())
		assert.FileExists(t, path)
	})
	t.Run("Write after Close is an error", func(t *testing.T) {
		sink, _ := open(t, video.GIF, "o.gif")
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
		assert.EqualError(t, sink.Write(testFrame(1)), "frame sink is closed")
	})
	t.Run("Close twice after a failure returns the failure both times", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "echo kaput >&2; exit 1")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		first := sink.Close()
		require.Error(t, first)
		assert.Same(t, first, sink.Close())
	})
	t.Run("a write failure is sticky and Close returns the same error", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "echo kaput >&2; exit 1")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		var first error
		for i := 0; i < 200 && first == nil; i++ {
			first = sink.Write(testFrame(0))
		}
		require.Error(t, first)
		assert.Same(t, first, sink.Write(testFrame(0)))
		assert.Same(t, first, sink.Close())
	})
	t.Run("an ffmpeg that stops reading but keeps running is killed", func(t *testing.T) {
		dir := t.TempDir()
		bin := script(t, "exec 0<&-\nexec sleep 30")
		sink, err := ffmpeg.Encoder{Binary: bin}.Open(context.Background(), spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.NoError(t, err)
		start := time.Now()
		var writeErr error
		for i := 0; i < 200 && writeErr == nil; i++ {
			writeErr = sink.Write(testFrame(0))
		}
		require.Error(t, writeErr)
		assert.Less(t, time.Since(start), 10*time.Second)
		assert.Error(t, sink.Close())
		assert.Empty(t, entries(t, dir))
	})
	t.Run("the finished file is readable by others", func(t *testing.T) {
		requireTools(t)
		path := filepath.Join(t.TempDir(), "o.gif")
		encode(t, spec(path, video.GIF), testFrame, 3)
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	})
}

func openWithin(t *testing.T, s video.EncodeSpec) (video.FrameSink, error) {
	t.Helper()
	type result struct {
		sink video.FrameSink
		err  error
	}
	done := make(chan result, 1)
	go func() {
		sink, err := ffmpeg.Encoder{}.Open(context.Background(), s)
		done <- result{sink, err}
	}()
	select {
	case r := <-done:
		return r.sink, r.err
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Open blocked")
		return nil, nil
	}
}

func TestSpecialFiles(t *testing.T) {
	requireTools(t)
	fifo := func(t *testing.T, dir string, name string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, syscall.Mkfifo(path, 0o644))
		return path
	}

	audioCases := map[string]func(t *testing.T, dir string) string{
		"a FIFO": func(t *testing.T, dir string) string { return fifo(t, dir, "pipe.wav") },
		"a symlink to a FIFO": func(t *testing.T, dir string) string {
			target := fifo(t, dir, "pipe.wav")
			link := filepath.Join(dir, "link.wav")
			require.NoError(t, os.Symlink(target, link))
			return link
		},
		"a dangling symlink": func(t *testing.T, dir string) string {
			link := filepath.Join(dir, "dangling.wav")
			require.NoError(t, os.Symlink(filepath.Join(dir, "gone.wav"), link))
			return link
		},
		"a directory": func(t *testing.T, dir string) string { return dir },
		"a file without read permission": func(t *testing.T, dir string) string {
			path := filepath.Join(dir, "locked.wav")
			writeWAV(t, path, 1)
			require.NoError(t, os.Chmod(path, 0))
			return path
		},
	}
	for name, make := range audioCases {
		t.Run("audio that is "+name+" fails fast", func(t *testing.T) {
			if os.Geteuid() == 0 && name == "a file without read permission" {
				return
			}
			dir := t.TempDir()
			s := spec(filepath.Join(dir, "o.mp4"), video.MP4)
			s.Audio = make(t, dir)
			sink, err := openWithin(t, s)
			require.Error(t, err)
			assert.Nil(t, sink)
			assert.Contains(t, err.Error(), "audio")
			assert.NotContains(t, entries(t, dir), "o.mp4")
		})
	}

	t.Run("an output path that is a directory fails fast", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "o.mp4")
		require.NoError(t, os.Mkdir(out, 0o755))
		_, err := openWithin(t, spec(out, video.MP4))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "directory")
		assert.Equal(t, []string{"o.mp4"}, entries(t, dir))
	})
	t.Run("an output directory that is a FIFO fails fast", func(t *testing.T) {
		dir := t.TempDir()
		pipe := fifo(t, dir, "pipe")
		_, err := openWithin(t, spec(filepath.Join(pipe, "o.mp4"), video.MP4))
		require.Error(t, err)
	})
	t.Run("an output directory without write permission fails fast", func(t *testing.T) {
		if os.Geteuid() == 0 {
			return
		}
		dir := filepath.Join(t.TempDir(), "ro")
		require.NoError(t, os.Mkdir(dir, 0o555))
		_, err := openWithin(t, spec(filepath.Join(dir, "o.mp4"), video.MP4))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "temporary")
	})
	t.Run("an output path that is a FIFO is replaced by the finished file", func(t *testing.T) {
		dir := t.TempDir()
		out := fifo(t, dir, "o.gif")
		sink, err := openWithin(t, spec(out, video.GIF))
		require.NoError(t, err)
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
		assert.Equal(t, "gif", probe(t, out).stream(t, "video").CodecName)
	})
	t.Run("an output path that is a symlink to a FIFO replaces the link and leaves the FIFO", func(t *testing.T) {
		dir := t.TempDir()
		target := fifo(t, dir, "pipe")
		out := filepath.Join(dir, "o.gif")
		require.NoError(t, os.Symlink(target, out))
		sink, err := openWithin(t, spec(out, video.GIF))
		require.NoError(t, err)
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
		info, err := os.Lstat(target)
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&os.ModeNamedPipe)
		assert.Equal(t, "gif", probe(t, out).stream(t, "video").CodecName)
	})
	t.Run("an output path that is a dangling symlink is replaced", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "o.gif")
		require.NoError(t, os.Symlink(filepath.Join(dir, "gone"), out))
		sink, err := openWithin(t, spec(out, video.GIF))
		require.NoError(t, err)
		require.NoError(t, sink.Write(testFrame(0)))
		require.NoError(t, sink.Close())
		assert.Equal(t, "gif", probe(t, out).stream(t, "video").CodecName)
	})
}
