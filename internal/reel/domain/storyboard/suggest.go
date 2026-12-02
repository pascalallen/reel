package storyboard

const (
	maxSuggestDistance = 2
	maxSuggestWord     = 64
)

func Suggest(word string, candidates []string) (string, bool) {
	target := []rune(word)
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
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
