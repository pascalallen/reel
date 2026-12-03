package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
)

const fixture = "testdata/order.yaml"

type probe struct {
	Streams []struct {
		CodecName string `json:"codec_name"`
		CodecType string `json:"codec_type"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
		Frames    string `json:"nb_read_frames"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (p probe) stream(kind string) (codec string, frames int, ok bool) {
	for _, s := range p.Streams {
		if s.CodecType == kind {
			frames, _ := strconv.Atoi(s.Frames)
			return s.CodecName, frames, true
		}
	}
	return "", 0, false
}

func (p probe) seconds(t *testing.T) float64 {
	t.Helper()
	d, err := strconv.ParseFloat(p.Format.Duration, 64)
	require.NoError(t, err)
	return d
}

func ffprobe(t *testing.T, path string) probe {
	t.Helper()
	_, err := exec.LookPath("ffprobe")
	require.NoError(t, err, "ffprobe must be installed")
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-show_streams", "-show_format", "-of", "json", path).Output()
	require.NoError(t, err)
	var p probe
	require.NoError(t, json.Unmarshal(out, &p))
	return p
}

func invoke(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

var summary = regexp.MustCompile(`^(.+): (\d+)×(\d+), (\d+) fps, (\d+\.\d) s, (\d+(\.\d)? ?(B|KB|MB))\n$`)

func TestRender(t *testing.T) {
	t.Run("an MP4 with the generated Soundtrack has an h264 and an aac stream of the printed duration", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "order.mp4")

		code, stdout, stderr := invoke(t, "render", fixture, "-o", out, "--size", "540p", "--fps", "10")

		require.Equal(t, 0, code, stderr)
		m := summary.FindStringSubmatch(stdout)
		require.NotNil(t, m, stdout)
		assert.Equal(t, out, m[1])
		assert.Equal(t, "960", m[2])
		assert.Equal(t, "540", m[3])
		assert.Equal(t, "10", m[4])
		printed, err := strconv.ParseFloat(m[5], 64)
		require.NoError(t, err)
		assert.Greater(t, printed, 10.0)
		p := ffprobe(t, out)
		video, frames, ok := p.stream("video")
		require.True(t, ok)
		assert.Equal(t, "h264", video)
		assert.InDelta(t, printed*10, float64(frames), 1.5)
		audio, _, ok := p.stream("audio")
		require.True(t, ok)
		assert.Equal(t, "aac", audio)
		assert.InDelta(t, printed, p.seconds(t), 0.2)
	})

	t.Run("--no-music leaves the audio stream out", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "silent.mp4")

		code, _, stderr := invoke(t, "render", fixture, "-o", out, "--size", "540p", "--fps", "10", "--no-music")

		require.Equal(t, 0, code, stderr)
		p := ffprobe(t, out)
		_, _, hasVideo := p.stream("video")
		_, _, hasAudio := p.stream("audio")
		assert.True(t, hasVideo)
		assert.False(t, hasAudio)
	})

	t.Run("a GIF has the expected number of frames and no audio", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "order.gif")

		code, stdout, stderr := invoke(t, "render", fixture, "-o", out, "--fps", "5", "--from", "1s", "--to", "5s")

		require.Equal(t, 0, code, stderr)
		assert.Contains(t, stdout, "960×540, 5 fps, 4.0 s")
		p := ffprobe(t, out)
		codec, frames, ok := p.stream("video")
		require.True(t, ok)
		assert.Equal(t, "gif", codec)
		assert.Equal(t, 20, frames)
		_, _, hasAudio := p.stream("audio")
		assert.False(t, hasAudio)
	})

	t.Run("--from and --to give the shorter duration", func(t *testing.T) {
		dir := t.TempDir()
		whole := filepath.Join(dir, "whole.mp4")
		part := filepath.Join(dir, "part.mp4")

		code, _, stderr := invoke(t, "render", fixture, "-o", whole, "--size", "540p", "--fps", "10")
		require.Equal(t, 0, code, stderr)
		code, stdout, stderr := invoke(t, "render", fixture, "-o", part, "--size", "540p", "--fps", "10", "--from", "2s", "--to", "5s")

		require.Equal(t, 0, code, stderr)
		assert.Contains(t, stdout, ", 3.0 s")
		assert.InDelta(t, 3.0, ffprobe(t, part).seconds(t), 0.2)
		assert.Greater(t, ffprobe(t, whole).seconds(t), 10.0)
	})

	t.Run("flags may follow the storyboard and the default output is the base name in the current directory", func(t *testing.T) {
		src, err := os.ReadFile(fixture)
		require.NoError(t, err)
		dir := t.TempDir()
		file := filepath.Join(dir, "checkout.yaml")
		require.NoError(t, os.WriteFile(file, src, 0o600))
		t.Chdir(dir)

		code, stdout, stderr := invoke(t, "render", "checkout.yaml", "--size", "540p", "--fps", "5", "--to", "2s", "--no-music")

		require.Equal(t, 0, code, stderr)
		assert.True(t, strings.HasPrefix(stdout, "checkout.mp4: 960×540, 5 fps, 2.0 s"), stdout)
		assert.FileExists(t, filepath.Join(dir, "checkout.mp4"))
	})

	t.Run("progress lines go to stderr every ten percent when it is not a terminal", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "order.mp4")

		code, stdout, stderr := invoke(t, "render", fixture, "-o", out, "--size", "540p", "--fps", "10", "--no-music")

		require.Equal(t, 0, code)
		assert.NotContains(t, stdout, "rendering")
		assert.Equal(t, "rendering 10%\nrendering 20%\nrendering 30%\nrendering 40%\nrendering 50%\nrendering 60%\nrendering 70%\nrendering 80%\nrendering 90%\nrendering 100%\n", stderr)
	})

	t.Run("an invalid storyboard prints file:line:column problems and exits one", func(t *testing.T) {
		file := storyboardFile(t, "video: x\nscenes:\n  - bogus: nope\n")
		out := filepath.Join(t.TempDir(), "x.mp4")

		code, _, stderr := invoke(t, "render", file, "-o", out)

		assert.Equal(t, 1, code)
		assert.Regexp(t, regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(file)+`:\d+:\d+: `), stderr)
		assert.NoFileExists(t, out)
	})

	t.Run("text that cannot fit prints the compile problem without a position and exits one", func(t *testing.T) {
		file := storyboardFile(t, "video: x\nscenes:\n  - title: "+strings.Repeat("W", storyboard.MaxHeading)+"\n")
		out := filepath.Join(t.TempDir(), "x.mp4")

		code, _, stderr := invoke(t, "render", file, "-o", out)

		assert.Equal(t, 1, code)
		assert.True(t, strings.HasPrefix(stderr, file+": scene 1 (title): the word "), stderr)
		assert.NotRegexp(t, regexp.MustCompile(`^`+regexp.QuoteMeta(file)+`:\d+:\d+:`), stderr)
		assert.NoFileExists(t, out)
	})

	t.Run("a missing ffmpeg prints the install hint before any work and exits one", func(t *testing.T) {
		ffmpegBinary = "reel-test-no-such-ffmpeg"
		t.Cleanup(func() { ffmpegBinary = "" })
		out := filepath.Join(t.TempDir(), "x.mp4")

		code, stdout, stderr := invoke(t, "render", fixture, "-o", out)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "brew install ffmpeg")
		assert.NotContains(t, stderr, "rendering")
		assert.NoFileExists(t, out)
	})

	t.Run("a missing ffmpeg is reported before the storyboard is read", func(t *testing.T) {
		ffmpegBinary = "reel-test-no-such-ffmpeg"
		t.Cleanup(func() { ffmpegBinary = "" })
		file := storyboardFile(t, "video: x\nscenes:\n  - bogus: nope\n")

		code, _, stderr := invoke(t, "render", file, "-o", filepath.Join(t.TempDir(), "x.mp4"))

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "brew install ffmpeg")
		assert.NotContains(t, stderr, file+":")
	})

	t.Run("a missing music file is a failed run", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "x.mp4")

		code, _, stderr := invoke(t, "render", fixture, "-o", out, "--size", "540p", "--music", filepath.Join(t.TempDir(), "none.mp3"))

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "audio file")
		assert.NoFileExists(t, out)
	})

	t.Run("a missing storyboard file is a failed run", func(t *testing.T) {
		code, _, stderr := invoke(t, "render", filepath.Join(t.TempDir(), "none.yaml"), "-o", filepath.Join(t.TempDir(), "x.mp4"))

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "open storyboard")
	})

	t.Run("an empty range is a failed run", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "x.mp4")

		code, _, stderr := invoke(t, "render", fixture, "-o", out, "--from", "5s", "--to", "2s")

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, "empty")
		assert.NoFileExists(t, out)
	})

	t.Run("usage errors exit two", func(t *testing.T) {
		out := t.TempDir()
		tests := map[string][]string{
			"an unknown extension":           {"render", fixture, "-o", filepath.Join(out, "x.mov")},
			"no extension":                   {"render", fixture, "-o", filepath.Join(out, "x")},
			"an unknown flag":                {"render", fixture, "--loud"},
			"no storyboard":                  {"render"},
			"two storyboards":                {"render", fixture, fixture},
			"an unknown size":                {"render", fixture, "--size", "4k"},
			"a frame rate of zero":           {"render", fixture, "--fps", "-3"},
			"a frame rate above the limit":   {"render", fixture, "--fps", "61"},
			"a duration that does not parse": {"render", fixture, "--from", "soon"},
			"a negative start":               {"render", fixture, "--from", "-2s"},
			"music and no music":             {"render", fixture, "--music", "a.mp3", "--no-music"},
			"music for a GIF":                {"render", fixture, "-o", filepath.Join(out, "x.gif"), "--music", "a.mp3"},
		}
		for name, args := range tests {
			t.Run(name, func(t *testing.T) {
				code, stdout, stderr := invoke(t, args...)

				assert.Equal(t, 2, code, stderr)
				assert.Empty(t, stdout)
				assert.NotEmpty(t, stderr)
				entries, err := os.ReadDir(out)
				require.NoError(t, err)
				assert.Empty(t, entries)
			})
		}
	})

	t.Run("help exits zero", func(t *testing.T) {
		code, _, stderr := invoke(t, "render", "-h")

		assert.Equal(t, 0, code)
		assert.Contains(t, stderr, "Usage: reel render")
	})
}

func readPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	img, err := png.Decode(f)
	require.NoError(t, err)
	return img
}

func differs(img image.Image) bool {
	b := img.Bounds()
	corner := img.At(b.Min.X, b.Min.Y)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.At(x, y) != corner {
				return true
			}
		}
	}
	return false
}

func TestStill(t *testing.T) {
	background := theme.For(storyboard.Ink).Background

	t.Run("it writes a PNG of the requested size with the Theme background in the corner and something drawn", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "frame.png")

		code, stdout, stderr := invoke(t, "still", fixture, "--at", "1s", "-o", out, "--size", "720p")

		require.Equal(t, 0, code, stderr)
		assert.Equal(t, out+"\n", stdout)
		img := readPNG(t, out)
		assert.Equal(t, image.Rect(0, 0, 1280, 720), img.Bounds())
		r, g, b, _ := img.At(0, 0).RGBA()
		assert.Equal(t, [3]uint32{uint32(background.R) * 257, uint32(background.G) * 257, uint32(background.B) * 257}, [3]uint32{r, g, b})
		assert.True(t, differs(img))
	})

	t.Run("the default time is the end of the video and the default output is the base name", func(t *testing.T) {
		src, err := os.ReadFile(fixture)
		require.NoError(t, err)
		dir := t.TempDir()
		file := filepath.Join(dir, "checkout.yaml")
		require.NoError(t, os.WriteFile(file, src, 0o600))
		t.Chdir(dir)

		code, stdout, stderr := invoke(t, "still", "checkout.yaml", "--size", "540p")
		require.Equal(t, 0, code, stderr)
		require.Equal(t, "checkout.png\n", stdout)
		code, _, stderr = invoke(t, "still", "checkout.yaml", "--size", "540p", "--at", "9999s", "-o", "late.png")
		require.Equal(t, 0, code, stderr)
		code, _, stderr = invoke(t, "still", "checkout.yaml", "--size", "540p", "--at", "0s", "-o", "first.png")
		require.Equal(t, 0, code, stderr)

		def, err := os.ReadFile("checkout.png")
		require.NoError(t, err)
		late, err := os.ReadFile("late.png")
		require.NoError(t, err)
		first, err := os.ReadFile("first.png")
		require.NoError(t, err)
		assert.Equal(t, late, def)
		assert.NotEqual(t, first, def)
	})

	t.Run("flags may follow the storyboard", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "frame.png")

		code, _, stderr := invoke(t, "still", fixture, "-o", out, "--at", "0s", "--size", "540p")

		require.Equal(t, 0, code, stderr)
		assert.Equal(t, image.Rect(0, 0, 960, 540), readPNG(t, out).Bounds())
	})

	t.Run("--each writes one PNG per Cue in order and prints each path", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "stills", "nested")

		code, stdout, stderr := invoke(t, "still", fixture, "--each", dir, "--size", "540p")

		require.Equal(t, 0, code, stderr)
		names := []string{"01-title.png", "02-flow-step-1.png", "03-flow-step-2.png", "04-points-item-1.png", "05-points-item-2.png", "06-outro.png"}
		var want []string
		for _, n := range names {
			want = append(want, filepath.Join(dir, n))
		}
		assert.Equal(t, strings.Join(want, "\n")+"\n", stdout)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, entries, len(names))
		for _, p := range want {
			img := readPNG(t, p)
			assert.Equal(t, image.Rect(0, 0, 960, 540), img.Bounds())
			assert.True(t, differs(img), p)
		}
	})

	t.Run("an invalid storyboard prints file:line:column problems and writes nothing", func(t *testing.T) {
		file := storyboardFile(t, "video: x\nscenes:\n  - bogus: nope\n")
		out := filepath.Join(t.TempDir(), "x.png")

		code, _, stderr := invoke(t, "still", file, "-o", out)

		assert.Equal(t, 1, code)
		assert.Regexp(t, regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(file)+`:\d+:\d+: `), stderr)
		assert.NoFileExists(t, out)
	})

	t.Run("text that cannot fit prints the compile problem and exits one", func(t *testing.T) {
		file := storyboardFile(t, "video: x\nscenes:\n  - title: "+strings.Repeat("W", storyboard.MaxHeading)+"\n")
		dir := filepath.Join(t.TempDir(), "stills")

		code, _, stderr := invoke(t, "still", file, "--each", dir)

		assert.Equal(t, 1, code)
		assert.True(t, strings.HasPrefix(stderr, file+": scene 1 (title): the word "), stderr)
		assert.NoDirExists(t, dir)
	})

	t.Run("usage errors exit two", func(t *testing.T) {
		tests := map[string][]string{
			"an unknown flag":            {"still", fixture, "--loud"},
			"no storyboard":              {"still"},
			"an unknown size":            {"still", fixture, "--size", "tiny"},
			"a negative time":            {"still", fixture, "--at", "-1s"},
			"a time that does not parse": {"still", fixture, "--at", "later"},
			"each with a time":           {"still", fixture, "--each", t.TempDir(), "--at", "1s"},
			"each with an output":        {"still", fixture, "--each", t.TempDir(), "-o", "x.png"},
		}
		for name, args := range tests {
			t.Run(name, func(t *testing.T) {
				code, stdout, stderr := invoke(t, args...)

				assert.Equal(t, 2, code, stderr)
				assert.Empty(t, stdout)
			})
		}
	})

	t.Run("it does not need ffmpeg", func(t *testing.T) {
		ffmpegBinary = "reel-test-no-such-ffmpeg"
		t.Cleanup(func() { ffmpegBinary = "" })
		out := filepath.Join(t.TempDir(), "x.png")

		code, _, stderr := invoke(t, "still", fixture, "-o", out, "--size", "540p")

		assert.Equal(t, 0, code, stderr)
	})
}

func TestFileSize(t *testing.T) {
	t.Run("it names bytes, kilobytes and megabytes", func(t *testing.T) {
		assert.Equal(t, "999 B", fileSize(999))
		assert.Equal(t, "1.5 KB", fileSize(1500))
		assert.Equal(t, "1.2 MB", fileSize(1_234_567))
	})
}

func TestProgress(t *testing.T) {
	t.Run("a terminal gets one updating line that is cleared at the end", func(t *testing.T) {
		var buf bytes.Buffer
		p := &progress{w: &buf, live: true}

		p.update(1, 200)
		p.update(2, 200)
		p.update(100, 200)
		p.finish()

		assert.Equal(t, "\rrendering   0%\rrendering   1%\rrendering  50%\r\x1b[2K", buf.String())
	})

	t.Run("a pipe gets a line for each ten percent crossed, even when progress jumps", func(t *testing.T) {
		var buf bytes.Buffer
		p := &progress{w: &buf}

		p.update(5, 100)
		assert.Empty(t, buf.String())
		p.update(35, 100)
		assert.Equal(t, "rendering 10%\nrendering 20%\nrendering 30%\n", buf.String())
		p.update(35, 100)
		p.update(100, 100)
		p.finish()

		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		require.Len(t, lines, 10)
		for i, l := range lines {
			assert.Equal(t, "rendering "+strconv.Itoa((i+1)*10)+"%", l)
		}
	})
}
