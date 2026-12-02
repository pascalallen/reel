package lofi_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/cmplx"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/video"
	"github.com/pascalallen/reel/internal/reel/infrastructure/lofi"
)

var _ video.Soundtrack = lofi.Soundtrack{}

const (
	rate      = 48000
	beat      = 60.0 / 72.0
	barLength = 4 * beat
)

type wave struct {
	raw    []byte
	frames int
	left   []float64
	right  []float64
}

type key struct {
	d    time.Duration
	seed int64
}

var (
	renderedMu sync.Mutex
	rendered   = map[key][]byte{}
)

func render(t testing.TB, d time.Duration, seed int64) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, lofi.Soundtrack{}.Write(context.Background(), &buf, d, seed))
	return buf.Bytes()
}

func generate(t testing.TB, d time.Duration, seed int64) []byte {
	t.Helper()
	renderedMu.Lock()
	defer renderedMu.Unlock()
	if raw, ok := rendered[key{d, seed}]; ok {
		return raw
	}
	raw := render(t, d, seed)
	rendered[key{d, seed}] = raw
	return raw
}

func decode(t testing.TB, raw []byte) wave {
	t.Helper()
	require.GreaterOrEqual(t, len(raw), 44)
	require.Equal(t, "RIFF", string(raw[0:4]))
	require.Equal(t, "WAVE", string(raw[8:12]))
	require.Equal(t, "fmt ", string(raw[12:16]))
	require.Equal(t, "data", string(raw[36:40]))
	dataSize := int(binary.LittleEndian.Uint32(raw[40:44]))
	require.Equal(t, len(raw)-44, dataSize)
	frames := dataSize / 4
	w := wave{raw: raw, frames: frames, left: make([]float64, frames), right: make([]float64, frames)}
	for i := range frames {
		w.left[i] = float64(int16(binary.LittleEndian.Uint16(raw[44+4*i:]))) / 32768
		w.right[i] = float64(int16(binary.LittleEndian.Uint16(raw[46+4*i:]))) / 32768
	}
	return w
}

func expectedFrames(d time.Duration) int {
	return int(math.Round(d.Seconds() * rate))
}

func dBFS(x float64) float64 {
	return 20 * math.Log10(x)
}

func body(w wave) (int, int) {
	return int(1.5*rate) + rate/10, w.frames - 3*rate - rate/10
}

func rms(xs []float64) float64 {
	var sum float64
	for _, x := range xs {
		sum += x * x
	}
	return math.Sqrt(sum / float64(len(xs)))
}

func mean(xs []float64) float64 {
	var sum float64
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		step := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range size / 2 {
				u := a[start+k]
				v := a[start+k+size/2] * w
				a[start+k] = u + v
				a[start+k+size/2] = u - v
				w *= step
			}
		}
	}
}

func bandEnergy(xs []float64, bands [][2]float64) ([]float64, float64) {
	const size = 8192
	energies := make([]float64, len(bands))
	var total float64
	buf := make([]complex128, size)
	for start := 0; start+size <= len(xs); start += size {
		for i := range size {
			window := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(size))
			buf[i] = complex(xs[start+i]*window, 0)
		}
		fft(buf)
		for k := 1; k < size/2; k++ {
			power := real(buf[k])*real(buf[k]) + imag(buf[k])*imag(buf[k])
			freq := float64(k) * rate / size
			total += power
			for b, band := range bands {
				if freq >= band[0] && freq < band[1] {
					energies[b] += power
				}
			}
		}
	}
	for b := range energies {
		energies[b] /= total
	}
	return energies, total
}

func lowBandEnvelope(xs []float64) []float64 {
	w0 := 2 * math.Pi * 120 / rate
	alpha := math.Sin(w0) / math.Sqrt2
	cos := math.Cos(w0)
	a0 := 1 + alpha
	b0 := (1 - cos) / 2 / a0
	b1 := (1 - cos) / a0
	b2 := b0
	a1 := -2 * cos / a0
	a2 := (1 - alpha) / a0
	var z1, z2 float64
	const block = rate / 100
	env := make([]float64, 0, len(xs)/block)
	var acc float64
	for i, x := range xs {
		y := b0*x + z1
		z1 = b1*x - a1*y + z2
		z2 = b2*x - a2*y
		acc += y * y
		if (i+1)%block == 0 {
			env = append(env, acc)
			acc = 0
		}
	}
	return env
}

func autocorrelation(env []float64, lag int) float64 {
	m := mean(env)
	var num, den float64
	for i := range env {
		d := env[i] - m
		den += d * d
		if i+lag < len(env) {
			num += d * (env[i+lag] - m)
		}
	}
	return num / den
}

func TestSoundtrackFormat(t *testing.T) {
	t.Run("the header describes 48 kHz 16-bit stereo PCM with matching sizes", func(t *testing.T) {
		raw := generate(t, time.Second, 1)
		require.GreaterOrEqual(t, len(raw), 44)

		assert.Equal(t, uint32(len(raw)-8), binary.LittleEndian.Uint32(raw[4:8]))
		assert.Equal(t, uint32(16), binary.LittleEndian.Uint32(raw[16:20]))
		assert.Equal(t, uint16(1), binary.LittleEndian.Uint16(raw[20:22]))
		assert.Equal(t, uint16(2), binary.LittleEndian.Uint16(raw[22:24]))
		assert.Equal(t, uint32(48000), binary.LittleEndian.Uint32(raw[24:28]))
		assert.Equal(t, uint32(48000*4), binary.LittleEndian.Uint32(raw[28:32]))
		assert.Equal(t, uint16(4), binary.LittleEndian.Uint16(raw[32:34]))
		assert.Equal(t, uint16(16), binary.LittleEndian.Uint16(raw[34:36]))
		assert.Equal(t, uint32(len(raw)-44), binary.LittleEndian.Uint32(raw[40:44]))
	})

	t.Run("the length is exactly the rounded duration in sample frames", func(t *testing.T) {
		for _, d := range []time.Duration{
			500 * time.Millisecond,
			time.Second,
			7300 * time.Millisecond,
			12 * time.Second,
			10*time.Millisecond + 10*time.Microsecond,
			10*time.Millisecond + 11*time.Microsecond,
		} {
			w := decode(t, generate(t, d, 1))
			assert.Equal(t, expectedFrames(d), w.frames, d.String())
		}
	})
}

func TestSoundtrackTiny(t *testing.T) {
	t.Run("a Soundtrack of one or two frames is silence", func(t *testing.T) {
		for _, d := range []time.Duration{20 * time.Microsecond, 40 * time.Microsecond} {
			w := decode(t, generate(t, d, 1))
			assert.Equal(t, expectedFrames(d), w.frames)
			assert.Equal(t, make([]byte, 4*w.frames), w.raw[44:])
		}
	})

	t.Run("a duration shorter than half a frame gives an empty Soundtrack", func(t *testing.T) {
		w := decode(t, generate(t, time.Microsecond, 1))
		assert.Zero(t, w.frames)
	})
}

func TestSoundtrackLevel(t *testing.T) {
	long := decode(t, generate(t, 12*time.Second, 1))
	short := decode(t, generate(t, 500*time.Millisecond, 1))
	mid := decode(t, generate(t, 7300*time.Millisecond, 1))

	t.Run("the peak stays at or below minus 3 dBFS", func(t *testing.T) {
		for _, w := range []wave{long, short, mid} {
			for _, ch := range [][]float64{w.left, w.right} {
				var peak float64
				for _, x := range ch {
					peak = math.Max(peak, math.Abs(x))
				}
				assert.LessOrEqual(t, dBFS(peak), -3.0)
			}
		}
	})

	t.Run("the body sits between minus 25 and minus 21 dBFS RMS", func(t *testing.T) {
		from, to := body(long)
		for _, ch := range [][]float64{long.left[from:to], long.right[from:to]} {
			level := dBFS(rms(ch))
			assert.GreaterOrEqual(t, level, -25.0)
			assert.LessOrEqual(t, level, -21.0)
		}
	})

	t.Run("there is no DC offset in either channel", func(t *testing.T) {
		assert.Less(t, math.Abs(mean(long.left)), 1e-3)
		assert.Less(t, math.Abs(mean(long.right)), 1e-3)
	})

	t.Run("the first 5 ms and the final frame are silent", func(t *testing.T) {
		for _, w := range []wave{long, short, mid} {
			assert.Equal(t, make([]float64, rate*5/1000), w.left[:rate*5/1000])
			assert.Equal(t, make([]float64, rate*5/1000), w.right[:rate*5/1000])
			assert.Zero(t, w.left[w.frames-1])
			assert.Zero(t, w.right[w.frames-1])
		}
	})

	t.Run("the fades rise and fall instead of cutting in", func(t *testing.T) {
		from, to := body(long)
		bodyLevel := rms(long.left[from:to])
		assert.Less(t, rms(long.left[240:rate/10]), bodyLevel/4)
		assert.Less(t, rms(long.left[long.frames-rate/10:]), bodyLevel/4)
	})

	t.Run("a short Soundtrack shortens its fades and still plays at a readable level", func(t *testing.T) {
		for _, w := range []wave{short, mid} {
			assert.Greater(t, dBFS(rms(w.left)), -30.0)
		}
	})

	t.Run("no sample jumps far enough from its neighbours to click, at bar lines and fades included", func(t *testing.T) {
		for _, w := range []wave{long, short, mid} {
			for _, ch := range [][]float64{w.left, w.right} {
				var step, bend float64
				for i := 1; i < w.frames; i++ {
					step = math.Max(step, math.Abs(ch[i]-ch[i-1]))
					if i+1 < w.frames {
						bend = math.Max(bend, math.Abs(ch[i]-(ch[i-1]+ch[i+1])/2))
					}
				}
				assert.LessOrEqual(t, step, 0.1)
				assert.LessOrEqual(t, bend, 0.015)
			}
		}
	})
}

func TestSoundtrackSpectrum(t *testing.T) {
	w := decode(t, generate(t, 12*time.Second, 1))
	from, to := body(w)
	mono := make([]float64, to-from)
	for i := range mono {
		mono[i] = (w.left[from+i] + w.right[from+i]) / 2
	}

	t.Run("less than 2 percent of the energy lies above 8 kHz", func(t *testing.T) {
		shares, _ := bandEnergy(mono, [][2]float64{{8000, rate / 2}})
		assert.Less(t, shares[0], 0.02)
	})

	t.Run("most of the energy lies in the chord region between 60 Hz and 1 kHz", func(t *testing.T) {
		shares, _ := bandEnergy(mono, [][2]float64{{60, 1000}})
		assert.Greater(t, shares[0], 0.5)
	})

	t.Run("the low band pulses on the 72 BPM beat grid", func(t *testing.T) {
		env := lowBandEnvelope(mono)
		best, bestLag := -1.0, 0
		for lag := 30; lag <= 200; lag++ {
			if r := autocorrelation(env, lag); r > best {
				best, bestLag = r, lag
			}
		}
		beats := float64(bestLag) / 100 / beat
		assert.InDelta(t, math.Round(beats), beats, 0.03, "strongest lag %d blocks", bestLag)
		assert.Greater(t, best, 0.3)
		offGrid := autocorrelation(env, int(math.Round(beat*0.5*100)))
		assert.Greater(t, best, offGrid+0.2)
	})
}

func TestSoundtrackStereo(t *testing.T) {
	w := decode(t, generate(t, 12*time.Second, 1))
	from, to := body(w)
	l, r := w.left[from:to], w.right[from:to]

	t.Run("the channels differ", func(t *testing.T) {
		assert.NotEqual(t, l, r)
	})

	t.Run("the channels correlate positively so the mix survives mono", func(t *testing.T) {
		ml, mr := mean(l), mean(r)
		var num, dl, dr float64
		for i := range l {
			num += (l[i] - ml) * (r[i] - mr)
			dl += (l[i] - ml) * (l[i] - ml)
			dr += (r[i] - mr) * (r[i] - mr)
		}
		correlation := num / math.Sqrt(dl*dr)
		assert.Greater(t, correlation, 0.3)
		assert.Less(t, correlation, 0.999)
	})

	t.Run("no 200 ms of the mix loses more than 3 dB when the channels are summed to mono", func(t *testing.T) {
		const window = rate / 5
		for start := 0; start+window <= len(l); start += window {
			var stereo, mono float64
			for i := start; i < start+window; i++ {
				stereo += (l[i]*l[i] + r[i]*r[i]) / 2
				m := (l[i] + r[i]) / 2
				mono += m * m
			}
			assert.LessOrEqual(t, 10*math.Log10(stereo/mono), 3.0, "window at %d", start)
		}
	})
}

func TestSoundtrackDeterminism(t *testing.T) {
	t.Run("the same duration and seed give identical bytes", func(t *testing.T) {
		assert.True(t, bytes.Equal(render(t, time.Second, 1), generate(t, time.Second, 1)))
	})

	t.Run("a different seed gives different bytes", func(t *testing.T) {
		assert.False(t, bytes.Equal(generate(t, time.Second, 1), generate(t, time.Second, 2)))
	})

	t.Run("a longer Soundtrack begins with the same samples as a shorter one", func(t *testing.T) {
		long := generate(t, 12*time.Second, 1)
		short := generate(t, 7300*time.Millisecond, 1)
		prefix := 44 + 4*rate*4
		assert.True(t, bytes.Equal(long[44:prefix], short[44:prefix]))
	})
}

type failingWriter struct {
	limit   int
	written int
}

var errBroken = errors.New("disk full")

func (f *failingWriter) Write(p []byte) (int, error) {
	if f.written+len(p) > f.limit {
		return 0, errBroken
	}
	f.written += len(p)
	return len(p), nil
}

type headerFailingWriter struct {
	writes int
}

func (h *headerFailingWriter) Write(p []byte) (int, error) {
	h.writes++
	if h.writes == 1 {
		return 0, errBroken
	}
	return len(p), nil
}

type cancellingWriter struct {
	cancel context.CancelFunc
	writes int
}

func (c *cancellingWriter) Write(p []byte) (int, error) {
	c.writes++
	if c.writes == 2 {
		c.cancel()
	}
	return len(p), nil
}

func TestSoundtrackErrors(t *testing.T) {
	t.Run("a zero or negative duration is rejected", func(t *testing.T) {
		for _, d := range []time.Duration{0, -time.Second} {
			err := lofi.Soundtrack{}.Write(context.Background(), io.Discard, d, 1)
			assert.ErrorContains(t, err, "positive", d.String())
		}
	})

	t.Run("a duration over 10 minutes is rejected and 10 minutes is not", func(t *testing.T) {
		err := lofi.Soundtrack{}.Write(context.Background(), io.Discard, 10*time.Minute+time.Millisecond, 1)
		assert.ErrorContains(t, err, "10m0s")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err = lofi.Soundtrack{}.Write(ctx, io.Discard, 10*time.Minute, 1)
		assert.ErrorIs(t, err, context.Canceled)
	})

	t.Run("a cancelled context stops before any output", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var buf bytes.Buffer
		err := lofi.Soundtrack{}.Write(ctx, &buf, time.Minute, 1)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, buf.Len())
	})

	t.Run("a context cancelled part-way stops within a bar", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := &cancellingWriter{cancel: cancel}
		err := lofi.Soundtrack{}.Write(ctx, w, time.Minute, 1)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 2, w.writes)
	})

	t.Run("a writer that fails part-way returns its error wrapped", func(t *testing.T) {
		for _, limit := range []int{0, 44} {
			err := lofi.Soundtrack{}.Write(context.Background(), &failingWriter{limit: limit}, 2*time.Second, 1)
			assert.ErrorIs(t, err, errBroken)
			assert.NotEqual(t, errBroken, err)
		}
	})

	t.Run("a writer that fails on the header stops the Soundtrack there", func(t *testing.T) {
		w := &headerFailingWriter{}
		err := lofi.Soundtrack{}.Write(context.Background(), w, 2*time.Second, 1)
		assert.ErrorIs(t, err, errBroken)
		assert.Equal(t, 1, w.writes)
	})
}

func allocated(t *testing.T, d time.Duration) uint64 {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	require.NoError(t, lofi.Soundtrack{}.Write(context.Background(), io.Discard, d, 1))
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestSoundtrackMemory(t *testing.T) {
	t.Run("memory does not grow with the duration", func(t *testing.T) {
		short := allocated(t, time.Second)
		long := allocated(t, 4*time.Second)
		assert.Less(t, long, short+256<<10, "1 s allocated %d bytes, 4 s allocated %d", short, long)
		assert.Less(t, long, uint64(16<<20))
	})
}

func BenchmarkSoundtrack75s(b *testing.B) {
	for b.Loop() {
		require.NoError(b, lofi.Soundtrack{}.Write(context.Background(), io.Discard, 75*time.Second, 1))
	}
}
