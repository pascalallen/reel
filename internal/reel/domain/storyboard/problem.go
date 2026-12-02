package storyboard

import "strings"

type Problem struct {
	Path    string
	Message string
}

type Invalid struct {
	Problems []Problem
}

func (e *Invalid) Error() string {
	lines := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		lines = append(lines, p.Path+": "+p.Message)
	}
	return strings.Join(lines, "\n")
}
