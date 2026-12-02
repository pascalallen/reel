package storyboard

import "time"

type Theme string

const (
	Ink   Theme = "ink"
	Paper Theme = "paper"
)

type Kind int

const (
	Title Kind = iota + 1
	Flow
	Points
	Outro
)

func (k Kind) String() string {
	switch k {
	case Title:
		return "title"
	case Flow:
		return "flow"
	case Points:
		return "points"
	case Outro:
		return "outro"
	}
	return "unknown"
}

type Storyboard struct {
	Video  string
	Theme  Theme
	Scenes []Scene
}

type Scene struct {
	Kind    Kind
	Heading string
	Note    string
	Lanes   []Lane
	Groups  []Group
	Edges   []Chain
	Steps   []Step
	Items   []string
}

type Lane struct {
	Nodes []Node
}

type Node struct {
	ID    string
	Label string
}

type Group struct {
	Label string
	Nodes []string
}

type Chain []string

type Edge struct {
	From string
	To   string
}

func (c Chain) Edges() []Edge {
	if len(c) < 2 {
		return nil
	}
	edges := make([]Edge, 0, len(c)-1)
	for i := 1; i < len(c); i++ {
		edges = append(edges, Edge{From: c[i-1], To: c[i]})
	}
	return edges
}

type Step struct {
	Focus []Chain
	Say   string
	Hold  time.Duration
}
