package lofi

import (
	"math"
	"math/rand/v2"
)

const (
	beatFrames   = sampleRate * 60 / 72
	barFrames    = 4 * beatFrames
	swingFrames  = beatFrames * 58 / 100
	strumFrames  = sampleRate * 12 / 1000
	msFrames     = sampleRate / 1000
	damperFrames = 150 * msFrames
	melodyFrames = 1200 * msFrames
)

type chord struct {
	root     int
	voicings [2][4]int
	melody   [4]int
}

var progression = [4]chord{
	{root: 38, voicings: [2][4]int{{53, 57, 60, 64}, {60, 64, 65, 69}}, melody: [4]int{69, 72, 74, 76}},
	{root: 43, voicings: [2][4]int{{53, 57, 59, 64}, {59, 64, 65, 69}}, melody: [4]int{67, 69, 71, 74}},
	{root: 36, voicings: [2][4]int{{52, 55, 59, 62}, {59, 62, 64, 67}}, melody: [4]int{67, 71, 74, 76}},
	{root: 33, voicings: [2][4]int{{55, 59, 60, 64}, {60, 64, 67, 71}}, melody: [4]int{67, 69, 72, 76}},
}

type note struct {
	start  int
	length int
	freq   float64
	vel    float64
	pan    float64
}

type hit struct {
	start int
	vel   float64
	pan   float64
}

type score struct {
	piano  []note
	bass   []note
	kicks  []hit
	snares []hit
	hats   []hit
}

func stream(seed int64, bar int, kind uint64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), uint64(bar)<<2|kind))
}

func midiFreq(m int) float64 {
	return 440 * math.Pow(2, float64(m-69)/12)
}

func between(r *rand.Rand, lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func compose(seed int64, bar int) score {
	r := stream(seed, bar, 0)
	form := stream(seed, bar/4, 2).IntN(2)
	c := progression[bar%4]
	next := progression[(bar+1)%4]
	var s score

	type strike struct {
		at  int
		vel float64
	}
	strikes := []strike{{at: r.IntN(3 * msFrames), vel: between(r, 0.85, 1)}}
	if r.Float64() >= 0.15 {
		offsets := [3]int{beatFrames + swingFrames, 2 * beatFrames, 2*beatFrames + swingFrames}
		strikes = append(strikes, strike{at: offsets[r.IntN(3)] + r.IntN(3*msFrames), vel: between(r, 0.65, 0.8)})
	}
	for k, st := range strikes {
		end := barFrames
		if k+1 < len(strikes) {
			end = strikes[k+1].at
		}
		for i, m := range c.voicings[form] {
			start := st.at + i*strumFrames + r.IntN(2*msFrames)
			s.piano = append(s.piano, note{
				start:  start,
				length: end + damperFrames - start,
				freq:   midiFreq(m),
				vel:    st.vel * between(r, 0.92, 1),
				pan:    -0.3 + 0.2*float64(i),
			})
		}
	}
	if r.Float64() < 0.35 {
		s.piano = append(s.piano, note{
			start:  3*beatFrames + swingFrames + r.IntN(3*msFrames),
			length: melodyFrames,
			freq:   midiFreq(c.melody[r.IntN(4)]),
			vel:    between(r, 0.4, 0.5),
			pan:    0.15,
		})
	}

	release := 30 * msFrames
	second := 2*beatFrames + swingFrames
	s.bass = append(s.bass, note{start: 0, length: second - release, freq: midiFreq(c.root), vel: 1})
	if r.Float64() < 0.25 {
		passing := 3*beatFrames + swingFrames
		step := 1
		if r.IntN(2) == 0 {
			step = -1
		}
		s.bass = append(s.bass,
			note{start: second, length: passing - second - release, freq: midiFreq(c.root), vel: 0.9},
			note{start: passing, length: barFrames - passing - release, freq: midiFreq(next.root + step), vel: 0.7},
		)
	} else {
		s.bass = append(s.bass, note{start: second, length: barFrames - second - release, freq: midiFreq(c.root), vel: 0.9})
	}

	s.kicks = append(s.kicks, hit{start: 0, vel: 1}, hit{start: 2 * beatFrames, vel: 0.85})
	if r.Float64() < 0.35 {
		s.kicks = append(s.kicks, hit{start: beatFrames + swingFrames, vel: 0.5})
	}
	for _, b := range []int{1, 3} {
		s.snares = append(s.snares, hit{start: b*beatFrames + r.IntN(4*msFrames), vel: between(r, 0.85, 1), pan: -0.1})
	}
	for b := range 4 {
		for _, off := range []int{0, swingFrames} {
			vel := between(r, 0.6, 0.8)
			if off > 0 {
				vel = between(r, 0.35, 0.55)
			}
			if r.Float64() < 0.08 {
				continue
			}
			s.hats = append(s.hats, hit{start: b*beatFrames + off + r.IntN(3*msFrames), vel: vel, pan: 0.35})
		}
	}
	return s
}
