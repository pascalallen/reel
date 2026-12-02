package ffmpeg_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/video"
	"github.com/pascalallen/reel/internal/reel/infrastructure/ffmpeg"
)

const (
	width  = 320
	height = 180
	fps    = 30
	frames = 60
)

func requireTools(t *testing.T) {
	t.Helper()
	_, err := exec.LookPath("ffmpeg")
	require.NoError(t, err, "ffmpeg must be installed")
	_, err = exec.LookPath("ffprobe")
	require.NoError(t, err, "ffprobe must be installed")
}

func testFrame(i int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	sky := color.RGBA{R: 24, G: 52, B: 98, A: 255}
	sand := color.RGBA{R: 242, G: 232, B: 207, A: 255}
	bar := color.RGBA{R: 214, G: 64, B: 52, A: 255}
	x := i * (width - 40) / (frames - 1)
	for y := 0; y < height; y++ {
		for px := 0; px < width; px++ {
			c := sky
			if y >= height/2 {
				c = sand
			}
			if px >= x && px < x+40 && y >= 60 && y < 120 {
				c = bar
			}
			img.SetRGBA(px, y, c)
		}
	}
	return img
}

func spec(path string, format video.Format) video.EncodeSpec {
	return video.EncodeSpec{
		Path:     path,
		Format:   format,
		Width:    width,
		Height:   height,
		FPS:      fps,
		Duration: 2 * time.Second,
	}
}

func encode(t *testing.T, s video.EncodeSpec, frame func(i int) *image.RGBA, count int) {
	t.Helper()
	sink, err := ffmpeg.Encoder{}.Open(context.Background(), s)
	require.NoError(t, err)
	for i := 0; i < count; i++ {
		require.NoError(t, sink.Write(frame(i)))
	}
	require.NoError(t, sink.Close())
}

type stream struct {
	CodecName  string `json:"codec_name"`
	CodecType  string `json:"codec_type"`
	PixFmt     string `json:"pix_fmt"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	RFrameRate string `json:"r_frame_rate"`
	Duration   string `json:"duration"`
	Frames     string `json:"nb_read_frames"`
}

func (s stream) seconds(t *testing.T) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s.Duration, 64)
	require.NoError(t, err)
	return v
}

type probed struct {
	Streams []stream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (p probed) stream(t *testing.T, kind string) stream {
	t.Helper()
	for _, s := range p.Streams {
		if s.CodecType == kind {
			return s
		}
	}
	require.Failf(t, "no stream", "no %s stream in %+v", kind, p.Streams)
	return stream{}
}

func probe(t *testing.T, path string) probed {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-print_format", "json",
		"-show_streams", "-show_format", "file:"+path).Output()
	require.NoError(t, err)
	var p probed
	require.NoError(t, json.Unmarshal(out, &p))
	return p
}

func topLevelAtoms(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var names []string
	for off := 0; off+8 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[off : off+4]))
		names = append(names, string(data[off+4:off+8]))
		if size == 1 {
			size = int(binary.BigEndian.Uint64(data[off+8 : off+16]))
		}
		if size < 8 {
			break
		}
		off += size
	}
	return names
}

func decodeFrame(t *testing.T, path string, n int) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", "file:"+path,
		"-vf", "select=eq(n\\,"+strconv.Itoa(n)+")", "-fps_mode", "passthrough", "-frames:v", "1",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-").Output()
	require.NoError(t, err)
	require.Len(t, out, width*height*4)
	return out
}

func psnr(a []byte, b []byte) float64 {
	var sum float64
	var n float64
	for i := 0; i+3 < len(a); i += 4 {
		for c := 0; c < 3; c++ {
			d := float64(a[i+c]) - float64(b[i+c])
			sum += d * d
			n++
		}
	}
	if sum == 0 {
		return math.Inf(1)
	}
	return 10 * math.Log10(255*255/(sum/n))
}

func writeWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	writeSamples(t, path, int(seconds*44100))
}

func writeSamples(t *testing.T, path string, n int) {
	t.Helper()
	const rate = 44100
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+n*2))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(rate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(n*2))
	for i := 0; i < n; i++ {
		v := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/rate))
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o644))
}

func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-ffmpeg")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	return path
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func meanVolume(t *testing.T, path string, from float64) float64 {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "info", "-ss", strconv.FormatFloat(from, 'f', 3, 64),
		"-t", "0.1", "-i", "file:"+path, "-vn", "-af", "volumedetect", "-f", "null", "-").CombinedOutput()
	require.NoError(t, err, string(out))
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, "mean_volume:"); i >= 0 {
			db, err := strconv.ParseFloat(strings.Fields(line[i+len("mean_volume:"):])[0], 64)
			require.NoError(t, err)
			return db
		}
	}
	require.Fail(t, "no volumedetect output", string(out))
	return 0
}

func decodePCM(t *testing.T, path string) []int16 {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", "file:"+path, "-vn", "-ac", "1", "-ar", "48000",
		"-f", "s16le", "-").Output()
	require.NoError(t, err)
	pcm := make([]int16, len(out)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(out[2*i:]))
	}
	return pcm
}

func rmsDB(pcm []int16, from float64, to float64) float64 {
	a, b := int(from*48000), int(to*48000)
	if b > len(pcm) {
		b = len(pcm)
	}
	var sum float64
	for _, v := range pcm[a:b] {
		f := float64(v) / 32768
		sum += f * f
	}
	return 10 * math.Log10(sum/float64(b-a)+1e-12)
}
