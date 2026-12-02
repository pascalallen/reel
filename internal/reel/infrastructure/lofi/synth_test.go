package lofi

import (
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
