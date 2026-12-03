package timeline

import (
	"fmt"
	"math"
	"strings"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
)

type fitError struct {
	word  string
	lines int
}

func (e *fitError) message(what string) string {
	if e.word != "" {
		return fmt.Sprintf("the word %q is wider than the %s can hold; shorten that word or break it with a space", e.word, what)
	}
	return fmt.Sprintf("the %s needs more than %d lines at this size; shorten it", what, e.lines)
}

func fit(m picture.Measurer, font picture.Font, size, width float64, maxLines int, s string) ([]string, *fitError) {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil, nil
	}
	for _, w := range words {
		if m.Advance(font, size, w) > width {
			return nil, &fitError{word: w}
		}
	}
	n := len(words)
	inf := math.Inf(1)
	cost := make([][]float64, maxLines+1)
	from := make([][]int, maxLines+1)
	for k := range cost {
		cost[k] = make([]float64, n+1)
		from[k] = make([]int, n+1)
		for j := range cost[k] {
			cost[k][j] = inf
		}
	}
	cost[0][0] = 0
	for k := 1; k <= maxLines; k++ {
		for j := 1; j <= n; j++ {
			for i := j - 1; i >= 0; i-- {
				w := m.Advance(font, size, strings.Join(words[i:j], " "))
				if w > width {
					break
				}
				if c := math.Max(cost[k-1][i], w); c < cost[k][j] {
					cost[k][j], from[k][j] = c, i
				}
			}
		}
		if cost[k][n] < inf {
			lines := make([]string, k)
			j := n
			for l := k; l >= 1; l-- {
				i := from[l][j]
				lines[l-1] = strings.Join(words[i:j], " ")
				j = i
			}
			return lines, nil
		}
	}
	return nil, &fitError{lines: maxLines}
}

func widest(m picture.Measurer, font picture.Font, size float64, lines []string) float64 {
	w := 0.0
	for _, l := range lines {
		w = max(w, m.Advance(font, size, l))
	}
	return w
}

func fill(m picture.Measurer, font picture.Font, size, width float64, maxLines int, s string) ([]string, *fitError) {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil, nil
	}
	for _, w := range words {
		if m.Advance(font, size, w) > width {
			return nil, &fitError{word: w}
		}
	}
	var lines []string
	for i := 0; i < len(words); {
		j := i + 1
		for j < len(words) && m.Advance(font, size, strings.Join(words[i:j+1], " ")) <= width {
			j++
		}
		lines = append(lines, strings.Join(words[i:j], " "))
		i = j
	}
	if len(lines) > maxLines {
		return nil, &fitError{lines: maxLines}
	}
	return lines, nil
}
