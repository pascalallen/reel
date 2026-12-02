package timeline

import (
	"fmt"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
)

func flowScene(sc storyboard.Scene, i int, m picture.Measurer, th theme.Theme) (scene, []storyboard.Problem) {
	beats := max(len(sc.Steps), 1)
	heading, bottom, problems := headingSprite(sc, i, m, beats)
	f, ps := layoutFlow(sc, i, m, bottom+areaGap, captionTop-areaGap)
	problems = append(problems, ps...)
	captions := make([]*picture.Text, len(sc.Steps))
	for k, st := range sc.Steps {
		lines, ok := wrap(m, picture.Sans, captionSize, captionWidth, captionRunes, st.Say)
		if !ok || len(lines) > 2 {
			problems = append(problems, storyboard.Problem{Path: path(i, fmt.Sprintf("steps[%d].say", k)), Message: "the caption needs more than two lines; shorten it to about 120 characters"})
			continue
		}
		captions[k] = captionText(lines)
	}
	if len(problems) > 0 {
		return scene{}, problems
	}

	dim := look{strength: th.Dim}
	focused := look{strength: 1, accent: 1}
	nodeEnter := make([]int, len(f.nodes))
	nodeDelay := make([]time.Duration, len(f.nodes))
	nodeLooks := make([][]look, len(f.nodes))
	routeLooks := make([][]look, len(f.routes))
	for n := range f.nodes {
		nodeEnter[n] = beats
		nodeLooks[n] = steady(beats, plain)
	}
	for r := range f.routes {
		routeLooks[r] = steady(beats, plain)
	}
	nodeFocus := make([][]bool, beats)
	first := time.Duration(0)
	if heading != nil {
		first = stagger
	}
	if len(sc.Steps) == 0 {
		nodeFocus[0] = make([]bool, len(f.nodes))
		for n := range f.nodes {
			nodeEnter[n] = 0
			nodeDelay[n] = first + time.Duration(n)*stagger
		}
	}
	for k, st := range sc.Steps {
		nodeFocus[k] = make([]bool, len(f.nodes))
		slot := time.Duration(0)
		if k == 0 {
			slot = first
		}
		for _, ch := range st.Focus {
			for _, id := range ch {
				n, ok := f.byID[id]
				if !ok {
					continue
				}
				nodeFocus[k][n] = true
				if nodeEnter[n] > k {
					nodeEnter[n] = k
					nodeDelay[n] = slot
					slot += stagger
				}
			}
		}
		for n := range f.nodes {
			nodeLooks[n][k] = dim
			if nodeFocus[k][n] {
				nodeLooks[n][k] = focused
			}
		}
		for r, rt := range f.routes {
			routeLooks[r][k] = dim
			if nodeFocus[k][rt.from] && nodeFocus[k][rt.to] {
				routeLooks[r][k] = focused
			}
		}
	}

	s := scene{stepped: len(sc.Steps) > 0, captions: captions}
	if heading != nil {
		s.sprites = append(s.sprites, *heading)
	}
	for _, g := range f.groups {
		enter, delay := beats, time.Duration(0)
		for _, n := range g.members {
			if nodeEnter[n] < enter || (nodeEnter[n] == enter && nodeDelay[n] < delay) {
				enter, delay = nodeEnter[n], nodeDelay[n]
			}
		}
		looks := steady(beats, plain)
		if len(sc.Steps) > 0 {
			for k := range looks {
				looks[k] = dim
				for _, n := range g.members {
					if nodeFocus[k][n] {
						looks[k] = plain
					}
				}
			}
		}
		s.sprites = append(s.sprites, sprite{paint: paintGroup, rect: g.box, enter: enter, delay: delay, looks: looks})
		if g.label != nil {
			s.sprites = append(s.sprites, sprite{paint: paintMuted, text: *g.label, enter: enter, delay: delay, looks: steady(beats, plain)})
		}
	}
	for r, rt := range f.routes {
		enter := max(nodeEnter[rt.from], nodeEnter[rt.to])
		var delay time.Duration
		if nodeEnter[rt.from] == enter {
			delay = nodeDelay[rt.from] + enterLen
		}
		if nodeEnter[rt.to] == enter {
			delay = max(delay, nodeDelay[rt.to])
		}
		s.sprites = append(s.sprites, sprite{
			paint: paintArrow,
			arrow: picture.Arrow{Points: rt.points, Width: strokeWidth, CornerRadius: cornerRadius, Head: true},
			enter: enter, delay: delay, looks: routeLooks[r],
		})
	}
	for n, nd := range f.nodes {
		s.sprites = append(s.sprites,
			sprite{paint: paintNode, rect: nd.box, enter: nodeEnter[n], delay: nodeDelay[n], looks: nodeLooks[n]},
			sprite{paint: paintText, text: nd.text, enter: nodeEnter[n], delay: nodeDelay[n], looks: nodeLooks[n]},
		)
	}
	reads := make([]time.Duration, 0, beats)
	holds := make([]time.Duration, 0, beats)
	for _, st := range sc.Steps {
		reads = append(reads, reading(stepMin, st.Say))
		holds = append(holds, st.Hold)
	}
	if len(sc.Steps) == 0 {
		reads = append(reads, reading(sceneMin, sc.Heading))
	}
	s.time(reads, holds)
	return s, nil
}
