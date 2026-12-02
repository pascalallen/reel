package timeline

import (
	"strings"
	"unicode/utf8"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
)

func wrap(m picture.Measurer, font picture.Font, size, width float64, maxRunes int, s string) ([]string, bool) {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if m.Advance(font, size, word) > width || (maxRunes > 0 && utf8.RuneCountInString(word) > maxRunes) {
			return nil, false
		}
		candidate := word
		if line != "" {
			candidate = line + " " + word
		}
		if m.Advance(font, size, candidate) <= width && (maxRunes == 0 || utf8.RuneCountInString(candidate) <= maxRunes) {
			line = candidate
			continue
		}
		lines = append(lines, line)
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines, true
}

func widest(m picture.Measurer, font picture.Font, size float64, lines []string) float64 {
	w := 0.0
	for _, l := range lines {
		w = max(w, m.Advance(font, size, l))
	}
	return w
}
