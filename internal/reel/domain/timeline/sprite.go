package timeline

import (
	"math"
	"slices"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
)

type paint int

const (
	paintText paint = iota
	paintMuted
	paintNode
	paintGroup
	paintArrow
	paintAccent
)

const (
	rise          = 8.0
	strokeWidth   = 2.0
	focusedStroke = 3.0
)

type look struct {
	strength float64
	accent   float64
}

var plain = look{strength: 1}

type sprite struct {
	paint paint
	rect  picture.Rect
	text  picture.Text
	arrow picture.Arrow
	enter int
	delay time.Duration
	looks []look
}

func lerp(a, b, f float64) float64 {
	return a + (b-a)*f
}

func mix(a, b picture.Colour, f float64) picture.Colour {
	if f <= 0 {
		return a
	}
	if f >= 1 {
		return b
	}
	ch := func(x, y uint8) uint8 {
		return uint8(math.Round(lerp(float64(x), float64(y), f)))
	}
	return picture.Colour{R: ch(a.R, b.R), G: ch(a.G, b.G), B: ch(a.B, b.B), A: ch(a.A, b.A)}
}

func (s sprite) item(th theme.Theme, beat int, local time.Duration, scene float64) (picture.Item, bool) {
	if s.enter > beat || beat >= len(s.looks) {
		return picture.Item{}, false
	}
	lk := s.looks[beat]
	entrance, progress := 1.0, 1.0
	if s.enter == beat {
		if s.paint == paintArrow {
			progress = easeInOut(fraction(local, s.delay, drawLen))
		} else {
			entrance = easeOut(fraction(local, s.delay, enterLen))
		}
	} else {
		prev := s.looks[beat-1]
		f := easeInOut(fraction(local, 0, focusLen))
		lk = look{strength: lerp(prev.strength, lk.strength, f), accent: lerp(prev.accent, lk.accent, f)}
	}
	opacity := entrance * lk.strength * scene
	dy := 0.0
	if entrance < 1 {
		dy = rise * (1 - entrance)
	}
	switch s.paint {
	case paintText, paintMuted:
		t := s.text
		t.Lines = slices.Clone(t.Lines)
		t.TopLeft.Y += dy
		c := th.Text
		if s.paint == paintMuted {
			c = th.Muted
		}
		t.Colour = c.WithOpacity(opacity)
		if t.Colour.A == 0 {
			return picture.Item{}, false
		}
		return picture.Item{Text: &t}, true
	case paintArrow:
		a := s.arrow
		a.Points = slices.Clone(a.Points)
		a.Progress = progress
		a.Colour = mix(th.Stroke, th.Accent, lk.accent).WithOpacity(opacity)
		a.Width = lerp(strokeWidth, focusedStroke, lk.accent)
		if a.Colour.A == 0 || a.Progress <= 0 {
			return picture.Item{}, false
		}
		return picture.Item{Arrow: &a}, true
	default:
		r := s.rect
		r.Dash = slices.Clone(r.Dash)
		r.Min.Y += dy
		r.Max.Y += dy
		switch s.paint {
		case paintNode:
			r.Fill = th.Surface.WithOpacity(opacity)
			r.Stroke = mix(th.Stroke, th.Accent, lk.accent).WithOpacity(opacity)
			r.StrokeWidth = lerp(strokeWidth, focusedStroke, lk.accent)
		case paintGroup:
			r.Fill = th.GroupFill.WithOpacity(opacity)
			r.Stroke = th.GroupStroke.WithOpacity(opacity)
		case paintAccent:
			r.Fill = th.Accent.WithOpacity(opacity)
		}
		if r.Fill.A == 0 && r.Stroke.A == 0 {
			return picture.Item{}, false
		}
		return picture.Item{Rect: &r}, true
	}
}

func steady(beats int, lk look) []look {
	out := make([]look, beats)
	for i := range out {
		out[i] = lk
	}
	return out
}
