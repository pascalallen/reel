package timeline

import "time"

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func fraction(t, start, length time.Duration) float64 {
	if length <= 0 {
		if t >= start {
			return 1
		}
		return 0
	}
	return clamp01(float64(t-start) / float64(length))
}

func easeOut(x float64) float64 {
	x = clamp01(x)
	u := 1 - x
	return 1 - u*u*u
}

func easeInOut(x float64) float64 {
	x = clamp01(x)
	if x < 0.5 {
		return 4 * x * x * x
	}
	u := -2*x + 2
	return 1 - u*u*u/2
}
