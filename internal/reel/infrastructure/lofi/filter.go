package lofi

import "math"

type biquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

func normalised(b0, b1, b2, a0, a1, a2 float64) biquad {
	return biquad{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

func lowPass(freq float64) biquad {
	w := 2 * math.Pi * freq / sampleRate
	alpha := math.Sin(w) / math.Sqrt2
	cos := math.Cos(w)
	return normalised((1-cos)/2, 1-cos, (1-cos)/2, 1+alpha, -2*cos, 1-alpha)
}

func highPass(freq float64) biquad {
	w := 2 * math.Pi * freq / sampleRate
	alpha := math.Sin(w) / math.Sqrt2
	cos := math.Cos(w)
	return normalised((1+cos)/2, -(1 + cos), (1+cos)/2, 1+alpha, -2*cos, 1-alpha)
}

func bandPass(freq, q float64) biquad {
	w := 2 * math.Pi * freq / sampleRate
	alpha := math.Sin(w) / (2 * q)
	cos := math.Cos(w)
	return normalised(alpha, 0, -alpha, 1+alpha, -2*cos, 1-alpha)
}

func (f *biquad) step(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}
