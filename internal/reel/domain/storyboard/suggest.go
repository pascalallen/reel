package storyboard

const (
	maxSuggestDistance = 2
	maxSuggestWord     = 64
)

func Suggest(word string, candidates []string) (string, bool) {
	target := []rune(word)
	if len(target) > maxSuggestWord {
		return "", false
	}
	best := ""
	bestDistance := maxSuggestDistance + 1
	for _, candidate := range candidates {
		other := []rune(candidate)
		if len(other) > maxSuggestWord || abs(len(other)-len(target)) > maxSuggestDistance {
			continue
		}
		d := distance(target, other)
		if d == 0 {
			continue
		}
		if d < bestDistance {
			best = candidate
			bestDistance = d
		}
	}
	return best, bestDistance <= maxSuggestDistance
}

func distance(a []rune, b []rune) int {
	const far = maxSuggestDistance + 1
	width := 2*maxSuggestDistance + 1
	previous := make([]int, width)
	current := make([]int, width)
	for k := range previous {
		previous[k] = far
	}
	for j := 0; j <= maxSuggestDistance && j <= len(b); j++ {
		previous[j+maxSuggestDistance] = j
	}
	for i := 1; i <= len(a); i++ {
		for k := range current {
			current[k] = far
		}
		for k := 0; k < width; k++ {
			j := i + k - maxSuggestDistance
			if j < 0 || j > len(b) {
				continue
			}
			best := far
			if j == 0 {
				best = i
			} else {
				cost := 1
				if a[i-1] == b[j-1] {
					cost = 0
				}
				best = previous[k] + cost
				if k+1 < width {
					best = min(best, previous[k+1]+1)
				}
				if k > 0 {
					best = min(best, current[k-1]+1)
				}
			}
			current[k] = min(best, far)
		}
		previous, current = current, previous
	}
	k := len(b) - len(a) + maxSuggestDistance
	if k < 0 || k >= width {
		return far
	}
	return previous[k]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
