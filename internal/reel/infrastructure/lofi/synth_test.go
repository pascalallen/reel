package lofi

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEnvelopeEdge(t *testing.T) {
	t.Run("a voice starts from zero and ramps up over its attack", func(t *testing.T) {
		assert.Zero(t, envelopeEdge(0, 1000, 100, 50))
		assert.InDelta(t, 0.5, envelopeEdge(50, 1000, 100, 50), 1e-12)
		assert.Equal(t, 1.0, envelopeEdge(100, 1000, 100, 50))
	})

	t.Run("a voice ramps down to its last frame instead of being cut", func(t *testing.T) {
		assert.Equal(t, 1.0, envelopeEdge(950, 1000, 100, 50))
		assert.InDelta(t, 0.5, envelopeEdge(975, 1000, 100, 50), 1e-12)
		assert.InDelta(t, 1.0/50, envelopeEdge(999, 1000, 100, 50), 1e-12)
	})

	t.Run("a voice shorter than its attack and release never exceeds either ramp", func(t *testing.T) {
		assert.InDelta(t, 0.05, envelopeEdge(5, 20, 100, 100), 1e-12)
	})
}

func TestGain(t *testing.T) {
	t.Run("a Soundtrack too short for any fade has a silent gain, not NaN", func(t *testing.T) {
		for frames := 1; frames <= 4; frames++ {
			s := newSynth(1, frames)
			for i := range frames {
				assert.Zero(t, s.gain(i), "frames %d frame %d", frames, i)
			}
		}
	})

	t.Run("the gain reaches full level between the fades and ends at zero", func(t *testing.T) {
		s := newSynth(1, 20*sampleRate)
		assert.Zero(t, s.gain(leadFrames))
		assert.Equal(t, 1.0, s.gain(10*sampleRate))
		assert.Zero(t, s.gain(20*sampleRate-1))
	})
}

func worstMonoDip(left, right []float64) float64 {
	const window = sampleRate / 5
	worst := 0.0
	for start := 0; start+window <= len(left); start += window {
		var stereo, mono float64
		for i := start; i < start+window; i++ {
			stereo += (left[i]*left[i] + right[i]*right[i]) / 2
			m := (left[i] + right[i]) / 2
			mono += m * m
		}
		if stereo == 0 {
			continue
		}
		worst = math.Max(worst, 10*math.Log10(stereo/mono))
	}
	return worst
}

func TestPianoMono(t *testing.T) {
	t.Run("a sustained piano note keeps its level when the channels are summed to mono", func(t *testing.T) {
		for _, m := range []int{48, 53, 60, 64, 69, 76} {
			for _, pan := range []float64{-0.3, 0.3} {
				s := newSynth(1, barFrames)
				s.limit = barFrames
				n := note{start: 0, length: 3 * sampleRate, freq: midiFreq(m), vel: 1, pan: pan}
				s.addPiano(n, 0)
				left := make([]float64, n.length)
				right := make([]float64, n.length)
				for i := range n.length {
					left[i], right[i] = s.piano[2*i], s.piano[2*i+1]
				}
				assert.LessOrEqual(t, worstMonoDip(left, right), 3.0, "note %d pan %.1f", m, pan)
				assert.NotEqual(t, left, right)
			}
		}
	})
}
