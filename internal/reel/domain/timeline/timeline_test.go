package timeline_test

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
)

func compile(t *testing.T, sb storyboard.Storyboard) timeline.Timeline {
	t.Helper()
	tl, err := timeline.Compile(sb, measurer{})
	require.NoError(t, err)
	return tl
}

func flowWithSteps(steps ...storyboard.Step) storyboard.Storyboard {
	return storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{{
		Kind:    storyboard.Flow,
		Heading: "Flow",
		Lanes:   []storyboard.Lane{{Nodes: []storyboard.Node{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}}},
		Edges:   []storyboard.Chain{{"a", "b"}},
		Steps:   steps,
	}}}
}

func text(p picture.Picture, s string) *picture.Text {
	for _, it := range p.Items {
		if it.Text != nil && strings.Join(it.Text.Lines, " ") == s {
			return it.Text
		}
	}
	return nil
}

func nodeBox(p picture.Picture, label string) *picture.Rect {
	l := text(p, label)
	if l == nil {
		return nil
	}
	for _, it := range p.Items {
		r := it.Rect
		if r != nil && r.Dash == nil && r.Min.X <= l.TopLeft.X && r.Max.X >= l.TopLeft.X+l.Width && r.Min.Y <= l.TopLeft.Y && r.Max.Y >= l.TopLeft.Y {
			return r
		}
	}
	return nil
}

func arrows(p picture.Picture) []picture.Arrow {
	var out []picture.Arrow
	for _, it := range p.Items {
		if it.Arrow != nil {
			out = append(out, *it.Arrow)
		}
	}
	return out
}

func TestTiming(t *testing.T) {
	t.Run("a step lasts 800 ms plus a second per fourteen runes of its caption", func(t *testing.T) {
		say := strings.Repeat("x", 42)
		cues := compile(t, flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: say})).Cues()

		require.Len(t, cues, 1)
		assert.Equal(t, 3800*time.Millisecond, cues[0].End-cues[0].Start)
	})

	t.Run("a step with a short caption lasts at least two seconds", func(t *testing.T) {
		cues := compile(t, flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: "Go."})).Cues()

		assert.Equal(t, 2*time.Second, cues[0].End-cues[0].Start)
	})

	t.Run("a hold is added after the minimum", func(t *testing.T) {
		cues := compile(t, flowWithSteps(
			storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: "Go.", Hold: 1500 * time.Millisecond},
			storyboard.Step{Focus: []storyboard.Chain{{"b"}}, Say: strings.Repeat("y", 28), Hold: time.Second},
		)).Cues()

		assert.Equal(t, 3500*time.Millisecond, cues[0].End-cues[0].Start)
		assert.Equal(t, 3800*time.Millisecond, cues[1].End-cues[1].Start)
	})

	t.Run("a title scene reads its heading and note and lasts at least three seconds", func(t *testing.T) {
		long := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: strings.Repeat("h", 40), Note: strings.Repeat("n", 30)}}}).Cues()
		short := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Outro, Heading: "Bye"}}}).Cues()

		assert.Equal(t, 5800*time.Millisecond, long[0].End-long[0].Start)
		assert.Equal(t, 3*time.Second, short[0].End-short[0].Start)
	})

	t.Run("each points item gets its own cue of at least two seconds", func(t *testing.T) {
		cues := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Points, Heading: "P", Items: []string{"One.", strings.Repeat("z", 56)}}}}).Cues()

		require.Len(t, cues, 2)
		assert.Equal(t, timeline.Cue{Scene: 0, Step: 0, Start: 0, End: 2 * time.Second}, cues[0])
		assert.Equal(t, timeline.Cue{Scene: 0, Step: 1, Start: 2 * time.Second, End: 6800 * time.Millisecond}, cues[1])
	})

	t.Run("scenes are separated by a fade out and a fade in", func(t *testing.T) {
		cues := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: "A"}, {Kind: storyboard.Outro, Heading: "B"}}}).Cues()

		assert.Equal(t, []timeline.Cue{
			{Scene: 0, Step: -1, Start: 0, End: 3 * time.Second},
			{Scene: 1, Step: -1, Start: 3250 * time.Millisecond, End: 6250 * time.Millisecond},
		}, cues)
	})

	t.Run("the video ends with a two and a half second hold after the last cue", func(t *testing.T) {
		tl := compile(t, searchPipeline(storyboard.Ink))
		cues := tl.Cues()

		assert.Equal(t, cues[len(cues)-1].End+2500*time.Millisecond, tl.Duration())
	})

	t.Run("the cues of a video run in order without overlapping", func(t *testing.T) {
		cues := compile(t, searchPipeline(storyboard.Ink)).Cues()

		require.Len(t, cues, 8)
		for i := 1; i < len(cues); i++ {
			assert.LessOrEqual(t, cues[i-1].End, cues[i].Start)
		}
		assert.Equal(t, []int{-1, 0, 1, 2, 0, 1, 2, -1}, steps(cues))
	})
}

func steps(cues []timeline.Cue) []int {
	out := make([]int, len(cues))
	for i, c := range cues {
		out[i] = c.Step
	}
	return out
}

func TestPictureAt(t *testing.T) {
	tl := compile(t, orderService(storyboard.Paper))
	cues := tl.Cues()
	th := theme.For(storyboard.Paper)

	t.Run("time before zero and after the end is clamped", func(t *testing.T) {
		assert.Equal(t, tl.PictureAt(0), tl.PictureAt(-time.Second))
		assert.Equal(t, tl.PictureAt(tl.Duration()), tl.PictureAt(tl.Duration()+time.Hour))
	})

	t.Run("the first instant of the video shows only the background", func(t *testing.T) {
		p := tl.PictureAt(0)

		assert.Equal(t, th.Background, p.Background)
		assert.Empty(t, p.Items)
	})

	t.Run("a node is absent before its first step, focused during it and dimmed after", func(t *testing.T) {
		before := tl.PictureAt(cues[0].End - time.Millisecond)
		during := tl.PictureAt(cues[1].End - time.Millisecond)
		after := tl.PictureAt(cues[2].End - time.Millisecond)

		assert.Nil(t, text(before, "Pricing"))
		require.NotNil(t, text(during, "Pricing"))
		assert.Equal(t, th.Text, text(during, "Pricing").Colour)
		assert.Equal(t, th.Accent, nodeBox(during, "Pricing").Stroke)
		assert.Greater(t, nodeBox(during, "Pricing").StrokeWidth, nodeBox(after, "Pricing").StrokeWidth)
		require.NotNil(t, text(after, "Pricing"))
		assert.Equal(t, th.Text.WithOpacity(th.Dim), text(after, "Pricing").Colour)
		assert.Equal(t, th.Stroke.WithOpacity(th.Dim), nodeBox(after, "Pricing").Stroke)
	})

	t.Run("a node enters with a rise and a fade", func(t *testing.T) {
		start := tl.PictureAt(cues[1].Start + 100*time.Millisecond)
		rest := tl.PictureAt(cues[1].End - time.Millisecond)

		entering := text(start, "Pricing")
		require.NotNil(t, entering)
		assert.Greater(t, entering.TopLeft.Y, text(rest, "Pricing").TopLeft.Y)
		assert.Less(t, entering.Colour.A, uint8(255))
	})

	t.Run("an edge appears exactly when both of its nodes have", func(t *testing.T) {
		assert.Len(t, arrows(tl.PictureAt(cues[0].End-time.Millisecond)), 1)
		assert.Len(t, arrows(tl.PictureAt(cues[1].End-time.Millisecond)), 3)
		assert.Len(t, arrows(tl.PictureAt(cues[2].End-time.Millisecond)), 5)
	})

	t.Run("an edge between two focused nodes carries the accent and the others are dimmed", func(t *testing.T) {
		as := arrows(tl.PictureAt(cues[1].End - time.Millisecond))
		accent := 0
		for _, a := range as {
			if a.Colour == th.Accent {
				accent++
			} else {
				assert.Equal(t, th.Stroke.WithOpacity(th.ArrowDim), a.Colour)
			}
		}
		assert.Equal(t, 1, accent)
	})

	t.Run("an arrow draws on after its source node has entered", func(t *testing.T) {
		early := arrows(tl.PictureAt(cues[0].Start + 200*time.Millisecond))
		late := arrows(tl.PictureAt(cues[0].End - time.Millisecond))

		assert.Empty(t, early)
		require.Len(t, late, 1)
		assert.Equal(t, 1.0, late[0].Progress)
	})

	t.Run("the caption changes 150 ms after its step starts", func(t *testing.T) {
		assert.NotNil(t, text(tl.PictureAt(cues[1].Start+100*time.Millisecond), "An order comes in and is checked."))
		assert.Nil(t, text(tl.PictureAt(cues[1].Start+100*time.Millisecond), "It is priced, and the stock is reserved."))
		assert.NotNil(t, text(tl.PictureAt(cues[1].Start+250*time.Millisecond), "It is priced, and the stock is reserved."))
		assert.Nil(t, text(tl.PictureAt(cues[1].Start+250*time.Millisecond), "An order comes in and is checked."))
	})

	t.Run("an earlier points item is dimmed and a later one is hidden", func(t *testing.T) {
		pl := compile(t, searchPipeline(storyboard.Ink))
		ink := theme.For(storyboard.Ink)
		pc := pl.Cues()[5]
		p := pl.PictureAt(pc.End - time.Millisecond)

		assert.Equal(t, ink.Text.WithOpacity(ink.Dim), text(p, "Good chunks matter more than a bigger model.").Colour)
		assert.Equal(t, ink.Text, text(p, "Every answer cites the chunks it was written from.").Colour)
		assert.Nil(t, text(p, "Re-index when the files change, not on every question."))
	})

	t.Run("a flow without steps shows everything at full strength", func(t *testing.T) {
		sb := flowWithSteps()
		p := compile(t, sb).PictureAt(2 * time.Second)

		assert.Equal(t, theme.For(storyboard.Ink).Text, text(p, "A").Colour)
		assert.Len(t, arrows(p), 1)
	})
}

func TestCompile(t *testing.T) {
	t.Run("an unbreakable label that does not fit a node in a lane of six is rejected with its path", func(t *testing.T) {
		sb := orderService(storyboard.Ink)
		sb.Scenes[0].Lanes[0].Nodes[2].Label = "OrderReconciliationQueue"

		_, err := timeline.Compile(sb, measurer{})

		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))
		require.Len(t, invalid.Problems, 1)
		assert.Equal(t, "scenes[0].lanes[0].price", invalid.Problems[0].Path)
		assert.Contains(t, invalid.Problems[0].Message, "OrderReconciliationQueue")
		assert.Contains(t, invalid.Problems[0].Message, "shorten")
	})

	t.Run("a long label wraps or steps down a size instead of failing", func(t *testing.T) {
		sb := orderService(storyboard.Ink)
		sb.Scenes[0].Lanes[0].Nodes[2].Label = "Pricing and discount rules"

		tl := compile(t, sb)
		p := tl.PictureAt(tl.Duration())

		l := text(p, "Pricing and discount rules")
		require.NotNil(t, l)
		assert.LessOrEqual(t, len(l.Lines), 2)
	})

	t.Run("a caption that needs a third line is rejected with its path", func(t *testing.T) {
		say := strings.Repeat("word ", 40)
		_, err := timeline.Compile(flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: say}), measurer{})

		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))
		assert.Equal(t, "scenes[0].steps[0].say", invalid.Problems[0].Path)
		assert.Contains(t, invalid.Problems[0].Message, "shorten")
	})

	t.Run("a heading that needs a third line is rejected with its path", func(t *testing.T) {
		_, err := timeline.Compile(storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: strings.Repeat("heading ", 15)}}}, measurer{})

		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))
		assert.Equal(t, "scenes[0].title", invalid.Problems[0].Path)
	})

	t.Run("every problem is reported, not just the first", func(t *testing.T) {
		sb := orderService(storyboard.Ink)
		sb.Scenes[0].Lanes[0].Nodes[2].Label = "OrderReconciliationQueue"
		sb.Scenes[0].Steps[1].Say = strings.Repeat("word ", 40)

		_, err := timeline.Compile(sb, measurer{})

		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))
		assert.Len(t, invalid.Problems, 2)
	})

	t.Run("an edge to a missing node or across two lanes is an error, not a panic", func(t *testing.T) {
		sb := searchPipeline(storyboard.Ink)
		sb.Scenes[1].Edges = append(sb.Scenes[1].Edges, storyboard.Chain{"answer", "nowhere"})
		sb.Scenes[1].Lanes = append(sb.Scenes[1].Lanes, storyboard.Lane{Nodes: []storyboard.Node{{ID: "far", Label: "Far"}}})
		sb.Scenes[1].Edges = append(sb.Scenes[1].Edges, storyboard.Chain{"upload", "far"})

		_, err := timeline.Compile(sb, measurer{})

		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))
		assert.Equal(t, "scenes[1].edges[3]", invalid.Problems[0].Path)
		assert.Equal(t, "scenes[1].edges[4]", invalid.Problems[1].Path)
	})

	t.Run("a storyboard without scenes is rejected", func(t *testing.T) {
		_, err := timeline.Compile(storyboard.Storyboard{}, measurer{})

		assert.Error(t, err)
	})

	t.Run("the zero timeline answers with an empty picture", func(t *testing.T) {
		var tl timeline.Timeline

		assert.Equal(t, time.Duration(0), tl.Duration())
		assert.Empty(t, tl.PictureAt(time.Second).Items)
		assert.Empty(t, tl.Cues())
	})
}

func TestGroupLabel(t *testing.T) {
	t.Run("a group label keeps full strength while its outline is dimmed", func(t *testing.T) {
		tl := compile(t, searchPipeline(storyboard.Ink))
		ink := theme.For(storyboard.Ink)
		p := tl.PictureAt(tl.Cues()[3].End - time.Millisecond)

		require.NotNil(t, text(p, "Ingestion"))
		assert.Equal(t, ink.Muted, text(p, "Ingestion").Colour)
		for _, it := range p.Items {
			if it.Rect != nil && it.Rect.Dash != nil {
				assert.Equal(t, ink.GroupStroke.WithOpacity(ink.Dim), it.Rect.Stroke)
			}
		}
	})
}

func TestRouting(t *testing.T) {
	t.Run("an edge between two nodes stacked in adjacent lanes runs straight down", func(t *testing.T) {
		sb := flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a", "b"}, {"c"}}, Say: "Down."})
		sb.Scenes[0].Lanes = []storyboard.Lane{{Nodes: []storyboard.Node{{ID: "a", Label: "A"}}}, {Nodes: []storyboard.Node{{ID: "b", Label: "B"}, {ID: "c", Label: "C"}}}}
		sb.Scenes[0].Lanes[0].Nodes = append(sb.Scenes[0].Lanes[0].Nodes, storyboard.Node{ID: "d", Label: "D"})
		sb.Scenes[0].Edges = []storyboard.Chain{{"a", "b"}}
		sb.Scenes[0].Steps[0].Focus = append(sb.Scenes[0].Steps[0].Focus, storyboard.Chain{"d"})
		tl := compile(t, sb)
		p := tl.PictureAt(tl.Duration())
		a, b := nodeBox(p, "A"), nodeBox(p, "B")
		require.NotNil(t, a)
		require.NotNil(t, b)

		as := arrows(p)
		require.Len(t, as, 1)
		assert.Len(t, as[0].Points, 2)
		assert.Equal(t, a.Max.Y, as[0].Points[0].Y)
		assert.Equal(t, b.Min.Y-8, as[0].Points[1].Y)
		assert.InDelta(t, (a.Min.X+a.Max.X)/2, as[0].Points[0].X, 12)
	})

	t.Run("an arrow from the node right above its target runs straight even inside a fan-in", func(t *testing.T) {
		top := sixLane("n0", "n1", "n2", "n3", "n4", "n5")
		low := sixLane("k0", "k1", "k2", "k3", "k4", "k5")
		tl := compile(t, flowOf([]storyboard.Lane{top, low}, nil, storyboard.Chain{"n1", "k2"}, storyboard.Chain{"n2", "k2"}, storyboard.Chain{"n3", "k2"}, storyboard.Chain{"n4", "k2"}))
		p := tl.PictureAt(tl.Duration())
		n2 := nodeBox(p, "N2")
		require.NotNil(t, n2)

		straight := 0
		for _, a := range arrows(p) {
			if a.Points[0].X > n2.Min.X && a.Points[0].X < n2.Max.X {
				assert.Len(t, a.Points, 2)
				straight++
			}
		}
		assert.Equal(t, 1, straight)
	})

	t.Run("two stacked nodes that each send an arrow across keep the two vertical runs apart", func(t *testing.T) {
		sb := storyboard.Storyboard{Scenes: []storyboard.Scene{{
			Kind:    storyboard.Flow,
			Heading: "Request and reply",
			Lanes: []storyboard.Lane{
				{Nodes: []storyboard.Node{{ID: "client", Label: "Client"}, {ID: "cache", Label: "Cache"}}},
				{Nodes: []storyboard.Node{{ID: "server", Label: "Server"}, {ID: "store", Label: "Store"}}},
			},
			Edges: []storyboard.Chain{{"client", "store"}, {"server", "cache"}},
			Steps: []storyboard.Step{{Focus: []storyboard.Chain{{"client", "store"}, {"server", "cache"}}, Say: "Across."}},
		}}}
		tl := compile(t, sb)
		as := arrows(tl.PictureAt(tl.Duration()))
		require.Len(t, as, 2)

		assert.GreaterOrEqual(t, math.Abs(as[0].Points[0].X-as[1].Points[0].X), 12.0)
		assert.Equal(t, 1, crossings(as[0].Points, as[1].Points))
	})
}

func TestGuards(t *testing.T) {
	problems := func(t *testing.T, sb storyboard.Storyboard) []storyboard.Problem {
		t.Helper()
		_, err := timeline.Compile(sb, measurer{})
		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid), "err = %v", err)
		return invalid.Problems
	}

	t.Run("a caption wraps by its measured width, not by how many characters it has", func(t *testing.T) {
		say := "aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mm"
		tl := compile(t, flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: say}))

		c := text(tl.PictureAt(tl.Duration()), say)
		require.NotNil(t, c)
		assert.Len(t, c.Lines, 1)
	})

	t.Run("a note that needs a third line is rejected with its path", func(t *testing.T) {
		ps := problems(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Outro, Heading: "Bye", Note: strings.Repeat("note ", 40)}}})

		assert.Equal(t, "scenes[0].note", ps[0].Path)
	})

	t.Run("a points item that needs a third line is rejected with its path", func(t *testing.T) {
		ps := problems(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Points, Heading: "P", Items: []string{"fine", strings.Repeat("item ", 40)}}}})

		assert.Equal(t, "scenes[0].items[1]", ps[0].Path)
	})

	t.Run("more points items than the screen holds are rejected", func(t *testing.T) {
		items := make([]string, 9)
		for i := range items {
			items[i] = strings.Repeat("long words ", 10)
		}
		ps := problems(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Points, Heading: "P", Items: items}}})

		assert.Equal(t, "scenes[0]", ps[0].Path)
	})

	t.Run("a scene of no known kind is rejected", func(t *testing.T) {
		ps := problems(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Heading: "?"}}})

		assert.Equal(t, "scenes[0]", ps[0].Path)
	})

	t.Run("an edge from a node to itself is rejected", func(t *testing.T) {
		sb := flowWithSteps()
		sb.Scenes[0].Edges = append(sb.Scenes[0].Edges, storyboard.Chain{"b", "b"})

		ps := problems(t, sb)

		assert.Equal(t, "scenes[0].edges[1]", ps[0].Path)
	})

	t.Run("an edge declared twice is drawn once", func(t *testing.T) {
		sb := flowWithSteps()
		sb.Scenes[0].Edges = append(sb.Scenes[0].Edges, storyboard.Chain{"a", "b"})
		tl := compile(t, sb)

		assert.Len(t, arrows(tl.PictureAt(tl.Duration())), 1)
	})

	t.Run("a node without a label shows its id", func(t *testing.T) {
		sb := flowWithSteps()
		sb.Scenes[0].Lanes[0].Nodes[0].Label = ""
		tl := compile(t, sb)

		assert.NotNil(t, text(tl.PictureAt(tl.Duration()), "a"))
	})

	t.Run("a long label steps down a size before it gives up", func(t *testing.T) {
		sb := orderService(storyboard.Ink)
		sb.Scenes[0].Lanes[0].Nodes[2].Label = "Pricing and discount rules"
		tl := compile(t, sb)

		l := text(tl.PictureAt(tl.Duration()), "Pricing and discount rules")
		require.NotNil(t, l)
		assert.Less(t, l.Size, 28.0)
	})

	t.Run("a long group label under a fan-in moves below its group, clear of the arrows", func(t *testing.T) {
		sb := storyboard.Storyboard{Scenes: []storyboard.Scene{{
			Kind:    storyboard.Flow,
			Heading: "Fan in",
			Lanes: []storyboard.Lane{
				{Nodes: []storyboard.Node{{ID: "p", Label: "P"}, {ID: "q", Label: "Q"}, {ID: "r", Label: "R"}}},
				{Nodes: []storyboard.Node{{ID: "s", Label: "S"}}},
			},
			Groups: []storyboard.Group{{Label: "A deliberately long name xyz", Nodes: []string{"s"}}},
			Edges:  []storyboard.Chain{{"p", "s"}, {"q", "s"}, {"r", "s"}},
			Steps:  []storyboard.Step{{Focus: []storyboard.Chain{{"p", "s"}, {"q", "s"}, {"r", "s"}}, Say: "In."}},
		}}}
		tl := compile(t, sb)
		p := tl.PictureAt(tl.Duration())

		l, s := text(p, "A deliberately long name xyz"), nodeBox(p, "S")
		require.NotNil(t, l)
		require.NotNil(t, s)
		assert.Greater(t, l.TopLeft.Y, s.Max.Y)
	})

	t.Run("a long group label on a narrow group at the right edge still fits", func(t *testing.T) {
		sb := orderService(storyboard.Ink)
		sb.Scenes[0].Groups = []storyboard.Group{{Label: "Fulfilment and delivery xyz", Nodes: []string{"ship"}}}
		tl := compile(t, sb)

		l := text(tl.PictureAt(tl.Duration()), "Fulfilment and delivery xyz")
		require.NotNil(t, l)
		assert.LessOrEqual(t, l.TopLeft.X+l.Width, picture.Width-96)
	})
}

func TestTransitions(t *testing.T) {
	t.Run("the old scene fades out and the new one fades in between scenes", func(t *testing.T) {
		tl := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: "First"}, {Kind: storyboard.Outro, Heading: "Second"}}})
		end := tl.Cues()[0].End

		out := text(tl.PictureAt(end+125*time.Millisecond), "First")
		in := text(tl.PictureAt(end+375*time.Millisecond), "Second")

		require.NotNil(t, out)
		assert.Less(t, out.Colour.A, uint8(255))
		assert.Greater(t, out.Colour.A, uint8(0))
		require.NotNil(t, in)
		assert.Less(t, in.Colour.A, uint8(255))
		assert.Nil(t, text(tl.PictureAt(end+375*time.Millisecond), "First"))
	})

	t.Run("a caption repeated by the next step stays on screen", func(t *testing.T) {
		tl := compile(t, flowWithSteps(
			storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: "Same words."},
			storyboard.Step{Focus: []storyboard.Chain{{"b"}}, Say: "Same words."},
		))
		c := text(tl.PictureAt(tl.Cues()[1].Start+100*time.Millisecond), "Same words.")

		require.NotNil(t, c)
		assert.Equal(t, uint8(255), c.Colour.A)
	})

	t.Run("a step that reveals a full flow at once settles before the step ends", func(t *testing.T) {
		var lanes []storyboard.Lane
		var chain storyboard.Chain
		var edges []storyboard.Chain
		for l := range 3 {
			var ns []storyboard.Node
			var laneChain storyboard.Chain
			for i := range 6 {
				id := string(rune('a'+l)) + string(rune('a'+i))
				ns = append(ns, storyboard.Node{ID: id, Label: id})
				laneChain = append(laneChain, id)
				chain = append(chain, id)
			}
			lanes = append(lanes, storyboard.Lane{Nodes: ns})
			edges = append(edges, laneChain)
		}
		edges = append(edges, storyboard.Chain{"af", "bf"}, storyboard.Chain{"bf", "cf"})
		tl := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{
			Kind: storyboard.Flow, Heading: "All at once", Lanes: lanes, Edges: edges,
			Steps: []storyboard.Step{{Focus: []storyboard.Chain{chain}, Say: "Go."}},
		}}})

		assert.Equal(t, tl.PictureAt(tl.Duration()), tl.PictureAt(tl.Cues()[0].End))
	})
}

func TestMoreGuards(t *testing.T) {
	t.Run("a flow heading that needs a third line is rejected with its path", func(t *testing.T) {
		sb := flowWithSteps()
		sb.Scenes[0].Heading = strings.Repeat("heading ", 20)

		_, err := timeline.Compile(sb, measurer{})

		var invalid *storyboard.Invalid
		require.True(t, errors.As(err, &invalid))
		assert.Equal(t, "scenes[0].flow", invalid.Problems[0].Path)
	})

	t.Run("a node focused again does not enter a second time", func(t *testing.T) {
		tl := compile(t, busyService(storyboard.Ink))
		cues := tl.Cues()
		rest := text(tl.PictureAt(cues[0].End-time.Millisecond), "API gateway")
		again := text(tl.PictureAt(cues[1].Start+100*time.Millisecond), "API gateway")

		require.NotNil(t, again)
		assert.Equal(t, rest.TopLeft, again.TopLeft)
		assert.Equal(t, rest.Colour, again.Colour)
	})

	t.Run("a group outline is at full strength while one of its nodes is in focus", func(t *testing.T) {
		tl := compile(t, searchPipeline(storyboard.Ink))
		ink := theme.For(storyboard.Ink)
		p := tl.PictureAt(tl.Cues()[1].End - time.Millisecond)

		found := false
		for _, it := range p.Items {
			if it.Rect != nil && it.Rect.Dash != nil {
				found = true
				assert.Equal(t, ink.GroupStroke, it.Rect.Stroke)
			}
		}
		assert.True(t, found)
	})

	t.Run("labels of neighbouring groups do not overlap", func(t *testing.T) {
		sb := orderService(storyboard.Ink)
		sb.Scenes[0].Groups = []storyboard.Group{
			{Label: "Checks and validation rules", Nodes: []string{"validate"}},
			{Label: "Prices", Nodes: []string{"price"}},
		}
		tl := compile(t, sb)
		p := tl.PictureAt(tl.Duration())

		a, b := text(p, "Checks and validation rules"), text(p, "Prices")
		require.NotNil(t, a)
		require.NotNil(t, b)
		assert.LessOrEqual(t, a.TopLeft.X+a.Width, b.TopLeft.X)
	})
}

func TestFocusDetails(t *testing.T) {
	t.Run("an edge with only one focused node is dimmed", func(t *testing.T) {
		tl := compile(t, busyService(storyboard.Ink))
		ink := theme.For(storyboard.Ink)
		p := tl.PictureAt(tl.Cues()[2].End - time.Millisecond)
		gateway, auth := nodeBox(p, "API gateway"), nodeBox(p, "Auth")

		n := 0
		for _, a := range arrows(p) {
			if a.Points[0].X == gateway.Max.X && a.Points[1].X == auth.Min.X-8 {
				n++
				assert.Equal(t, ink.Stroke.WithOpacity(ink.ArrowDim), a.Colour)
			}
		}
		assert.Equal(t, 1, n)
	})

	t.Run("a focused arrow is accent coloured and at least a pixel thicker than a dimmed one", func(t *testing.T) {
		for _, name := range []storyboard.Theme{storyboard.Ink, storyboard.Paper} {
			th := theme.For(name)
			sb := busyService(name)
			tl := compile(t, sb)
			p := tl.PictureAt(tl.Cues()[2].End - time.Millisecond)
			var focused, dimmed []picture.Arrow
			for _, a := range arrows(p) {
				if a.Colour == th.Accent {
					focused = append(focused, a)
				} else {
					dimmed = append(dimmed, a)
				}
			}
			require.NotEmpty(t, focused)
			require.NotEmpty(t, dimmed)
			for _, d := range dimmed {
				assert.Equal(t, th.Stroke.WithOpacity(th.ArrowDim), d.Colour)
				for _, f := range focused {
					assert.GreaterOrEqual(t, f.Width-d.Width, 1.0)
				}
			}
		}
	})

	t.Run("nodes entering together are staggered in focus order, each once", func(t *testing.T) {
		tl := compile(t, flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a", "b", "a"}}, Say: "Back and forth."}))
		p := tl.PictureAt(300 * time.Millisecond)

		a, b := text(p, "A"), text(p, "B")
		require.NotNil(t, a)
		require.NotNil(t, b)
		assert.Greater(t, a.Colour.A, b.Colour.A)
		assert.Less(t, a.TopLeft.Y, b.TopLeft.Y)
	})
}
