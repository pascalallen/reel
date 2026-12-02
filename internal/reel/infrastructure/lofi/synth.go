package lofi

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
)

const (
	accFrames     = 2 * barFrames
	delayFrames   = beatFrames * 3 / 4
	delaySpread   = 8 * msFrames
	tableSize     = 4096
	wobbleCycle   = 2 * sampleRate
	leadFrames    = 6 * msFrames
	fadeInFrames  = sampleRate * 3 / 2
	fadeOutFrames = 3 * sampleRate
)

const (
	pianoLevel    = 0.2
	delayWet      = 0.22
	delayFeedback = 0.2
	bassLevel     = 0.09
	kickLevel     = 0.26
	snareLevel    = 0.07
	hatLevel      = 0.05
	vinylLevel    = 0.0025
	masterGain    = 0.7
	limiterKnee   = 0.5
	limiterCeil   = 0.7
)

var sineTable = func() []float64 {
	t := make([]float64, tableSize+1)
	for i := range t {
		t[i] = math.Sin(2 * math.Pi * float64(i) / tableSize)
	}
	return t
}()

func sine(cycles float64) float64 {
	cycles -= math.Floor(cycles)
	x := cycles * tableSize
	i := int(x)
	f := x - float64(i)
	return sineTable[i] + f*(sineTable[i+1]-sineTable[i])
}

type synth struct {
	seed    int64
	frames  int
	limit   int
	fadeIn  int
	fadeOut int
	piano   []float64
	rhythm  []float64
	delay   [2][]float64
	delayAt [2]int
	lowPass [2]biquad
	vinyl   [2]float64
}

func newSynth(seed int64, frames int) *synth {
	return &synth{
		seed:    seed,
		frames:  frames,
		fadeIn:  min(fadeInFrames, frames/4),
		fadeOut: min(fadeOutFrames, frames/2),
		piano:   make([]float64, 2*accFrames),
		rhythm:  make([]float64, 2*accFrames),
		delay:   [2][]float64{make([]float64, delayFrames), make([]float64, delayFrames+delaySpread)},
		lowPass: [2]biquad{lowPass(3200), lowPass(3200)},
	}
}

func panGains(pan float64) (float64, float64) {
	angle := (pan + 1) * math.Pi / 4
	return math.Cos(angle) * math.Sqrt2, math.Sin(angle) * math.Sqrt2
}

func envelopeEdge(i, length, attack, release int) float64 {
	g := 1.0
	if i < attack {
		g = float64(i) / float64(attack)
	}
	if left := length - i; left < release {
		g = min(g, float64(left)/float64(release))
	}
	return g
}

func (s *synth) addPiano(n note, barStart int) {
	gl, gr := panGains(n.pan)
	inc := n.freq / sampleRate
	amp := pianoLevel * n.vel
	fast := math.Exp(-1 / (0.25 * sampleRate))
	slow := math.Exp(-1 / (1.5 * sampleRate))
	indexDecay := math.Exp(-1 / (0.3 * sampleRate))
	depth := 5.0 / 1200 * math.Ln2
	transient, body, idx := 0.4, 0.6, 1.0
	var p float64
	attack, release := 5*msFrames, damperFrames
	for i := range min(n.length, s.limit-n.start) {
		abs := barStart + n.start + i
		wobble := 1 + depth*sine(float64(abs%wobbleCycle)/wobbleCycle)
		index := (0.3 + 1.5*idx*(0.6+0.4*n.vel)) / (2 * math.Pi)
		a := amp * (transient + body) * envelopeEdge(i, n.length, attack, release)
		y := a * sine(p+index*sine(p))
		k := 2 * (n.start + i)
		s.piano[k] += gl * y
		s.piano[k+1] += gr * y
		p += inc * wobble
		if p > 1 {
			p--
		}
		transient *= fast
		body *= slow
		idx *= indexDecay
	}
}

func (s *synth) addBass(n note) {
	inc := n.freq / sampleRate
	decay := math.Exp(-1 / (0.9 * sampleRate))
	env, p := n.vel*bassLevel, 0.0
	for i := range min(n.length, s.limit-n.start) {
		y := env * envelopeEdge(i, n.length, 8*msFrames, 30*msFrames) * (sine(p) + 0.15*sine(2*p))
		k := 2 * (n.start + i)
		s.rhythm[k] += y
		s.rhythm[k+1] += y
		p += inc
		if p > 1 {
			p--
		}
		env *= decay
	}
}

func (s *synth) addKick(h hit) {
	length := 350 * msFrames
	sweep := math.Exp(-1 / (0.055 * sampleRate))
	decay := math.Exp(-1 / (0.12 * sampleRate))
	env, f, p := h.vel*kickLevel, 1.0, 0.0
	for i := range min(length, s.limit-h.start) {
		y := env * envelopeEdge(i, length, 2*msFrames, 30*msFrames) * sine(p)
		k := 2 * (h.start + i)
		s.rhythm[k] += y
		s.rhythm[k+1] += y
		p += (45 + 65*f) / sampleRate
		f *= sweep
		env *= decay
	}
}

func (s *synth) addNoiseHit(h hit, r *rand.Rand, filter biquad, length int, tau float64, level float64) {
	gl, gr := panGains(h.pan)
	decay := math.Exp(-1 / (tau * sampleRate))
	env := h.vel * level
	for i := range length {
		y := env * envelopeEdge(i, length, msFrames, 10*msFrames) * filter.step(2*r.Float64()-1)
		k := 2 * (h.start + i)
		s.rhythm[k] += gl * y
		s.rhythm[k+1] += gr * y
		env *= decay
	}
}

func softLimit(x float64) float64 {
	a := math.Abs(x)
	if a <= limiterKnee {
		return x
	}
	y := limiterKnee + (limiterCeil-limiterKnee)*math.Tanh((a-limiterKnee)/(limiterCeil-limiterKnee))
	return math.Copysign(y, x)
}

func fadeCurve(x float64) float64 {
	if x >= 1 {
		return 1
	}
	if x <= 0 {
		return 0
	}
	v := math.Sin(x * math.Pi / 2)
	return v * v
}

func (s *synth) gain(i int) float64 {
	in := fadeCurve(float64(i-leadFrames) / float64(max(s.fadeIn, 1)))
	out := fadeCurve(float64(s.frames-1-i) / float64(max(s.fadeOut, 1)))
	return in * out
}

func (s *synth) render(bar int, dst []byte) {
	barStart := bar * barFrames
	s.limit = s.frames - barStart
	sc := compose(s.seed, bar)
	noise := stream(s.seed, bar, 1)
	for _, n := range sc.piano {
		s.addPiano(n, barStart)
	}
	for _, n := range sc.bass {
		s.addBass(n)
	}
	for _, h := range sc.kicks {
		s.addKick(h)
	}
	for _, h := range sc.snares {
		s.addNoiseHit(h, noise, bandPass(1800, 1.2), 90*msFrames, 0.03, snareLevel)
	}
	for _, h := range sc.hats {
		s.addNoiseHit(h, noise, highPass(7000), 25*msFrames, 0.008, hatLevel)
	}
	count := len(dst) / bytesPerFrame
	for i := range count {
		var mix [2]float64
		wet := [2]float64{s.delay[0][s.delayAt[0]], s.delay[1][s.delayAt[1]]}
		for ch := range 2 {
			dry := s.piano[2*i+ch]
			s.delay[ch][s.delayAt[ch]] = dry + delayFeedback*wet[1-ch]
			s.vinyl[ch] += 0.05 * (2*noise.Float64() - 1 - s.vinyl[ch])
			mix[ch] = dry + delayWet*wet[ch] + s.rhythm[2*i+ch] + vinylLevel*s.vinyl[ch]
		}
		for ch := range 2 {
			s.delayAt[ch] = (s.delayAt[ch] + 1) % len(s.delay[ch])
		}
		g := s.gain(barStart + i)
		for ch := range 2 {
			y := s.lowPass[ch].step(mix[ch])
			v := softLimit(masterGain*y) * g
			binary.LittleEndian.PutUint16(dst[4*i+2*ch:], uint16(int16(math.Round(v*32767))))
		}
	}
	copy(s.piano, s.piano[2*barFrames:])
	clear(s.piano[2*(accFrames-barFrames):])
	copy(s.rhythm, s.rhythm[2*barFrames:])
	clear(s.rhythm[2*(accFrames-barFrames):])
}
