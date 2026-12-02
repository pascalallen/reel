package timeline

import (
	"sort"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
)

type Cue struct {
	Scene int
	Step  int
	Start time.Duration
	End   time.Duration
}

type Timeline struct {
	theme    theme.Theme
	scenes   []scene
	cues     []Cue
	duration time.Duration
}

type scene struct {
	start    time.Duration
	length   time.Duration
	fadeOut  bool
	stepped  bool
	beats    []time.Duration
	sprites  []sprite
	captions []*picture.Text
}

func Compile(sb storyboard.Storyboard, m picture.Measurer) (Timeline, error) {
	th := theme.For(sb.Theme)
	if len(sb.Scenes) == 0 {
		return Timeline{}, &storyboard.Invalid{Problems: []storyboard.Problem{{Path: "scenes", Message: "the storyboard needs at least one scene"}}}
	}
	var problems []storyboard.Problem
	scenes := make([]scene, 0, len(sb.Scenes))
	for i, sc := range sb.Scenes {
		s, ps := build(sc, i, m, th)
		problems = append(problems, ps...)
		scenes = append(scenes, s)
	}
	if len(problems) > 0 {
		return Timeline{}, &storyboard.Invalid{Problems: problems}
	}
	var cues []Cue
	var at time.Duration
	for i := range scenes {
		s := &scenes[i]
		s.start = at
		s.fadeOut = i < len(scenes)-1
		for k, b := range s.beats {
			end := s.length
			if k+1 < len(s.beats) {
				end = s.beats[k+1]
			}
			step := -1
			if s.stepped {
				step = k
			}
			cues = append(cues, Cue{Scene: i, Step: step, Start: at + b, End: at + end})
		}
		at += s.length
		if s.fadeOut {
			at += fade
		}
	}
	return Timeline{theme: th, scenes: scenes, cues: cues, duration: at + finalHold}, nil
}

func build(sc storyboard.Scene, i int, m picture.Measurer, th theme.Theme) (scene, []storyboard.Problem) {
	switch sc.Kind {
	case storyboard.Title:
		return titleScene(sc, i, m, titleSize)
	case storyboard.Outro:
		return titleScene(sc, i, m, outroSize)
	case storyboard.Flow:
		return flowScene(sc, i, m, th)
	case storyboard.Points:
		return pointsScene(sc, i, m, th)
	}
	return scene{}, []storyboard.Problem{{Path: path(i, ""), Message: "the scene has no known kind; start it with title, flow, points or outro"}}
}

func (tl Timeline) Duration() time.Duration {
	return tl.duration
}

func (tl Timeline) Cues() []Cue {
	return append([]Cue(nil), tl.cues...)
}

func (tl Timeline) PictureAt(t time.Duration) picture.Picture {
	p := picture.Picture{Background: tl.theme.Background}
	if len(tl.scenes) == 0 {
		return p
	}
	t = min(max(t, 0), tl.duration)
	i := sort.Search(len(tl.scenes), func(i int) bool { return tl.scenes[i].start > t }) - 1
	s := tl.scenes[max(i, 0)]
	local := t - s.start
	opacity := easeInOut(fraction(local, 0, fade))
	if s.fadeOut && local > s.length {
		opacity *= 1 - easeInOut(fraction(local, s.length, fade))
	}
	k := max(sort.Search(len(s.beats), func(k int) bool { return s.beats[k] > local })-1, 0)
	inBeat := local - s.beats[k]
	for _, sp := range s.sprites {
		if it, ok := sp.item(tl.theme, k, inBeat, opacity); ok {
			p.Items = append(p.Items, it)
		}
	}
	if it, ok := s.caption(tl.theme, k, inBeat, opacity); ok {
		p.Items = append(p.Items, it)
	}
	return p
}

func sameCaption(a, b *picture.Text) bool {
	if a == nil || b == nil || len(a.Lines) != len(b.Lines) {
		return false
	}
	for i := range a.Lines {
		if a.Lines[i] != b.Lines[i] {
			return false
		}
	}
	return true
}

func (s scene) caption(th theme.Theme, k int, local time.Duration, opacity float64) (picture.Item, bool) {
	if k >= len(s.captions) {
		return picture.Item{}, false
	}
	cur := s.captions[k]
	var prev *picture.Text
	if k > 0 {
		prev = s.captions[k-1]
	}
	show := cur
	switch {
	case sameCaption(prev, cur):
	case local < captionLag:
		show = prev
		opacity *= 1 - easeInOut(fraction(local, 0, captionLag))
	default:
		opacity *= easeInOut(fraction(local, captionLag, captionLen))
	}
	if show == nil {
		return picture.Item{}, false
	}
	t := *show
	t.Lines = append([]string(nil), show.Lines...)
	t.Colour = th.Text.WithOpacity(opacity)
	if t.Colour.A == 0 {
		return picture.Item{}, false
	}
	return picture.Item{Text: &t}, true
}

func (s *scene) time(reads []time.Duration, holds []time.Duration) {
	s.beats = make([]time.Duration, len(reads))
	var at time.Duration
	for k := range reads {
		s.beats[k] = at
		at += reads[k]
		if k < len(holds) {
			at += holds[k]
		}
	}
	s.length = at
}
