package storyboard

import (
	"fmt"
	"strings"
)

type Problem struct {
	Path    string
	Message string
	Line    int
	Column  int
}

func (p Problem) String() string {
	if p.Line > 0 {
		return fmt.Sprintf("%d:%d: %s", p.Line, p.Column, p.Message)
	}
	return p.Path + ": " + p.Message
}

type Invalid struct {
	Problems []Problem
}

func (e *Invalid) Error() string {
	lines := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		lines = append(lines, p.String())
	}
	return strings.Join(lines, "\n")
}
