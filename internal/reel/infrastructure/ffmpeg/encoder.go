package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/video"
)

var probeTimeout = 10 * time.Second

const (
	maxSide   = 7680
	maxPixels = 7680 * 4320
	maxFPS    = 60
	killDelay = 2 * time.Second
)

const installHint = "install it with `brew install ffmpeg` on macOS or `sudo apt-get install ffmpeg` on Debian or Ubuntu"

type Encoder struct {
	Binary string
}

func (e Encoder) binary() string {
	if e.Binary == "" {
		return "ffmpeg"
	}
	return e.Binary
}

func (e Encoder) Check(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, e.binary(), "-version").CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("check ffmpeg: %w", ctx.Err())
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("%s -version failed: %w: %s", e.binary(), err, strings.TrimSpace(string(out)))
		}
		return fmt.Errorf("ffmpeg is not available (%s): %w; %s", e.binary(), err, installHint)
	}
	return nil
}

func (e Encoder) Open(ctx context.Context, spec video.EncodeSpec) (video.FrameSink, error) {
	if err := validate(spec); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("open encoder: %w", err)
	}
	path, err := filepath.Abs(spec.Path)
	if err != nil {
		return nil, fmt.Errorf("resolve output path: %w", err)
	}
	audio := ""
	if spec.Format == video.MP4 && spec.Audio != "" {
		audio, err = filepath.Abs(spec.Audio)
		if err != nil {
			return nil, fmt.Errorf("resolve audio path: %w", err)
		}
	}
	if audio != "" {
		if err := e.probeAudio(ctx, audio); err != nil {
			return nil, err
		}
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".reel-*"+extension(spec.Format))
	if err != nil {
		return nil, fmt.Errorf("create temporary output: %w", err)
	}
	tmp := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("create temporary output: %w", err)
	}
	runCtx, kill := context.WithCancel(ctx)
	cmd := exec.CommandContext(runCtx, e.binary(), arguments(spec, tmp, audio)...)
	cmd.WaitDelay = killDelay
	tail := &tailBuffer{}
	cmd.Stderr = tail
	stdin, err := cmd.StdinPipe()
	if err != nil {
		kill()
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("open ffmpeg input: %w", err)
	}
	if err := cmd.Start(); err != nil {
		kill()
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("start ffmpeg (%s): %w; %s", e.binary(), err, installHint)
	}
	s := &sink{
		ctx:   ctx,
		spec:  spec,
		stdin: stdin,
		tail:  tail,
		kill:  kill,
		tmp:   tmp,
		path:  path,
		done:  make(chan struct{}),
	}
	go func() {
		s.waitErr = cmd.Wait()
		if s.waitErr != nil {
			_ = os.Remove(tmp)
		}
		close(s.done)
	}()
	return s, nil
}

func (e Encoder) probeAudio(ctx context.Context, audio string) error {
	pctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(pctx, e.binary(),
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-i", "file:"+audio, "-map", "0:a:0", "-t", "1", "-vn", "-ac", "1", "-f", "s16le", "-",
	).Output()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("probe audio: %w", ctx.Err())
		}
		if pctx.Err() != nil {
			return fmt.Errorf("audio file %s: probing took longer than %s", audio, probeTimeout)
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("audio file %s has no decodable audio: %s", audio, strings.TrimSpace(string(exit.Stderr)))
		}
		return fmt.Errorf("probe audio (%s): %w; %s", e.binary(), err, installHint)
	}
	if len(out) == 0 {
		return fmt.Errorf("audio file %s has no audio samples", audio)
	}
	return nil
}

func extension(format video.Format) string {
	if format == video.GIF {
		return ".gif"
	}
	return ".mp4"
}

func validate(spec video.EncodeSpec) error {
	if spec.Format != video.MP4 && spec.Format != video.GIF {
		return fmt.Errorf("format %d is neither MP4 nor GIF", spec.Format)
	}
	if spec.Width <= 0 || spec.Height <= 0 {
		return fmt.Errorf("size %dx%d must be positive", spec.Width, spec.Height)
	}
	if spec.Width > maxSide || spec.Height > maxSide || spec.Width*spec.Height > maxPixels {
		return fmt.Errorf("size %dx%d exceeds the %d pixel limit (7680x4320)", spec.Width, spec.Height, maxPixels)
	}
	if spec.Format == video.MP4 && (spec.Width%2 != 0 || spec.Height%2 != 0) {
		return fmt.Errorf("size %dx%d must be even for MP4", spec.Width, spec.Height)
	}
	if spec.FPS < 1 || spec.FPS > maxFPS {
		return fmt.Errorf("frame rate %d must be between 1 and %d", spec.FPS, maxFPS)
	}
	if spec.Duration <= 0 {
		return fmt.Errorf("duration %s must be positive", spec.Duration)
	}
	if spec.Path == "" {
		return errors.New("output path is empty")
	}
	dir := filepath.Dir(spec.Path)
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("output directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("output directory %s is not a directory", dir)
	}
	if target, err := os.Stat(spec.Path); err == nil && target.IsDir() {
		return fmt.Errorf("output path %s is a directory", spec.Path)
	}
	if spec.Format == video.MP4 && spec.Audio != "" {
		if err := readable(spec.Audio); err != nil {
			return fmt.Errorf("audio file: %w", err)
		}
	}
	return nil
}

func readable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

func arguments(spec video.EncodeSpec, tmp string, audio string) []string {
	fps := strconv.Itoa(spec.FPS)
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", spec.Width, spec.Height),
		"-r", fps,
		"-i", "-",
	}
	if spec.Format == video.GIF {
		return append(args,
			"-filter_complex", "split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=3",
			"-loop", "0",
			"-f", "gif",
			"file:"+tmp,
		)
	}
	seconds := strconv.FormatFloat(spec.Duration.Seconds(), 'f', 3, 64)
	if audio != "" && spec.FitAudio {
		args = append(args, "-stream_loop", "-1")
	}
	if audio != "" {
		args = append(args, "-t", seconds, "-i", "file:"+audio)
	}
	args = append(args, "-map", "0:v:0")
	if audio != "" {
		args = append(args, "-map", "1:a:0")
	}
	args = append(args,
		"-vf", "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p",
		"-c:v", "libx264", "-preset", "medium", "-crf", "18",
		"-pix_fmt", "yuv420p",
		"-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-color_range", "tv",
		"-r", fps, "-fps_mode", "cfr",
		"-movflags", "+faststart",
	)
	if audio == "" {
		args = append(args, "-an")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k", "-ar", "48000")
		if spec.FitAudio {
			args = append(args, "-af", fitFilter(spec.Duration))
		}
	}
	return append(args, "-f", "mp4", "file:"+tmp)
}

func fitFilter(d time.Duration) string {
	out := min(3.0, d.Seconds())
	start := max(0.0, d.Seconds()-out)
	return fmt.Sprintf(
		"loudnorm=I=-24:TP=-2:LRA=11,aresample=48000,afade=t=in:st=0:d=1.5,afade=t=out:st=%.3f:d=%.3f",
		start, out,
	)
}
