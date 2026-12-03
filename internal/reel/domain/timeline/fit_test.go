package timeline_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
)

func prose(n int) string {
	ws := []string{"the", "order", "service", "writes", "a", "row", "and", "then", "publishes", "an", "event", "to", "billing", "which", "charges", "the", "card"}
	s := ""
	for i := 0; ; i++ {
		next := ws[i%len(ws)]
		if s != "" {
			next = s + " " + next
		}
		if utf8.RuneCountInString(next) > n {
			break
		}
		s = next
	}
	for utf8.RuneCountInString(s) < n {
		s += "s"
	}
	return s
}

func captionOf(t *testing.T, say string) *picture.Text {
	t.Helper()
	tl := compile(t, flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a", "b"}}, Say: say}))
	c := text(tl.PictureAt(tl.Duration()), say)
	require.NotNil(t, c)
	return c
}

func onlyProblem(t *testing.T, sb storyboard.Storyboard) storyboard.Problem {
	t.Helper()
	_, err := timeline.Compile(sb, measurer{})
	var invalid *storyboard.Invalid
	require.True(t, errors.As(err, &invalid), "err = %v", err)
	require.Len(t, invalid.Problems, 1, "%v", invalid.Problems)
	return invalid.Problems[0]
}

func TestCaptionWrapping(t *testing.T) {
	url := "See https://example.com/docs/architecture/order-service-overview for more"
	require.Equal(t, 79, utf8.RuneCountInString(url+"!!!!!!"))
	for _, c := range []struct {
		say   string
		lines int
	}{
		{prose(1), 1},
		{prose(60), 1},
		{prose(61), 1},
		{url + "!!!!!!", 2},
		{prose(119), 2},
		{prose(120), 2},
	} {
		t.Run(fmt.Sprintf("a caption of %d runes lays out on %d lines inside the caption band", utf8.RuneCountInString(c.say), c.lines), func(t *testing.T) {
			cap := captionOf(t, c.say)

			assert.Len(t, cap.Lines, c.lines)
			assert.Equal(t, c.say, strings.Join(cap.Lines, " "))
			for _, l := range cap.Lines {
				assert.LessOrEqual(t, measurer{}.Advance(cap.Font, cap.Size, l), cap.Width)
			}
			assert.GreaterOrEqual(t, cap.TopLeft.X, 96.0)
			assert.LessOrEqual(t, cap.TopLeft.X+cap.Width, picture.Width-96)
		})
	}

	t.Run("the two lines of a long caption are balanced, not a full line and a short word", func(t *testing.T) {
		cap := captionOf(t, prose(100))

		require.Len(t, cap.Lines, 2)
		a, b := utf8.RuneCountInString(cap.Lines[0]), utf8.RuneCountInString(cap.Lines[1])
		assert.InDelta(t, a, b, 12)
	})

	t.Run("a caption whose one word is wider than the band is rejected naming the word", func(t *testing.T) {
		p := onlyProblem(t, flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a"}}, Say: "See " + strings.Repeat("x", 90)}))

		assert.Equal(t, "scenes[0].steps[0].say", p.Path)
		assert.Contains(t, p.Message, strings.Repeat("x", 90))
		assert.Contains(t, p.Message, "wider than the caption")
	})

	t.Run("a title note and a caption of the same text wrap the same way", func(t *testing.T) {
		say := prose(118)
		cap := captionOf(t, say)
		tl := compile(t, storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: "Hello", Note: say}}})

		note := text(tl.PictureAt(tl.Duration()), say)
		require.NotNil(t, note)
		assert.Equal(t, cap.Lines, note.Lines)
	})
}

func sixLane(ids ...string) storyboard.Lane {
	var l storyboard.Lane
	for _, id := range ids {
		l.Nodes = append(l.Nodes, storyboard.Node{ID: id, Label: strings.ToUpper(id)})
	}
	return l
}

func flowOf(lanes []storyboard.Lane, groups []storyboard.Group, edges ...storyboard.Chain) storyboard.Storyboard {
	var focus []storyboard.Chain
	for _, l := range lanes {
		for _, n := range l.Nodes {
			focus = append(focus, storyboard.Chain{n.ID})
		}
	}
	return storyboard.Storyboard{Scenes: []storyboard.Scene{{
		Kind:    storyboard.Flow,
		Heading: "Flow",
		Lanes:   lanes,
		Groups:  groups,
		Edges:   edges,
		Steps:   []storyboard.Step{{Focus: focus, Say: "All of it."}},
	}}}
}

func TestLabelWrapping(t *testing.T) {
	t.Run("a three-word label that needs three lines in a lane of six uses three lines and every node grows", func(t *testing.T) {
		lane := sixLane("a", "b", "c", "d", "e", "f")
		lane.Nodes[0].Label = "Order reservation worker"
		tl := compile(t, flowOf([]storyboard.Lane{lane}, nil, storyboard.Chain{"a", "b"}))
		p := tl.PictureAt(tl.Duration())

		l := text(p, "Order reservation worker")
		require.NotNil(t, l)
		assert.Len(t, l.Lines, 3)
		a, b := nodeBox(p, "Order reservation worker"), nodeBox(p, "B")
		require.NotNil(t, a)
		require.NotNil(t, b)
		assert.Equal(t, a.Max.Y-a.Min.Y, b.Max.Y-b.Min.Y)
		assert.GreaterOrEqual(t, a.Max.Y-a.Min.Y, 3*l.LineHeight)
	})

	worst := func(groups []storyboard.Group) storyboard.Storyboard {
		var lanes []storyboard.Lane
		for _, p := range []string{"a", "b", "c"} {
			lane := sixLane(p+"0", p+"1", p+"2", p+"3", p+"4", p+"5")
			for i := range lane.Nodes {
				lane.Nodes[i].Label = "Order reservation worker"
			}
			lanes = append(lanes, lane)
		}
		sb := flowOf(lanes, groups, storyboard.Chain{"a0", "b0", "c0"}, storyboard.Chain{"a2", "b3", "c4"}, storyboard.Chain{"b2", "a3"}, storyboard.Chain{"c5", "b5"}, storyboard.Chain{"a5", "b4"})
		sb.Scenes[0].Heading = prose(60)
		sb.Scenes[0].Steps[0].Say = prose(120)
		return sb
	}

	t.Run("three lanes of six three-line labels under a two-line heading still fit above the caption band", func(t *testing.T) {
		tl := compile(t, worst([]storyboard.Group{{Label: "Order intake", Nodes: []string{"a0", "a1"}}}))
		p := tl.PictureAt(tl.Duration())

		ns := nodes(p)
		require.Len(t, ns, 18)
		for _, n := range ns {
			assert.Less(t, n.Max.Y, picture.Height-96-88.0)
		}
	})

	t.Run("the worst case with two-line group labels in every lane is refused naming a lane to shorten", func(t *testing.T) {
		label := "Customer facing edge service"
		p := onlyProblem(t, worst([]storyboard.Group{{Label: label, Nodes: []string{"a0"}}, {Label: label, Nodes: []string{"b2"}}, {Label: label, Nodes: []string{"c5"}}}))

		assert.Equal(t, "scenes[0]", p.Path)
		assert.Contains(t, p.Message, "too tall")
		assert.Regexp(t, `lanes\[\d\]`, p.Message)
	})

	t.Run("a word wider than a node is rejected with the node's path and the word", func(t *testing.T) {
		lane := sixLane("a", "b", "c", "d", "e", "f")
		lane.Nodes[3].Label = "Orderreservationworkerxx"
		p := onlyProblem(t, flowOf([]storyboard.Lane{lane}, nil))

		assert.Equal(t, "scenes[0].lanes[0].d", p.Path)
		assert.Contains(t, p.Message, "Orderreservationworkerxx")
		assert.Contains(t, p.Message, "shorten")
	})

	t.Run("a label that needs a fourth line is rejected with the node's path", func(t *testing.T) {
		lane := sixLane("a", "b", "c", "d", "e", "f")
		lane.Nodes[1].Label = "Aaaaaaaaaaa bbbbbbbbbbb ccccccccccc ddddddddddd"
		p := onlyProblem(t, flowOf([]storyboard.Lane{lane}, nil))

		assert.Equal(t, "scenes[0].lanes[0].b", p.Path)
		assert.Contains(t, p.Message, "more than 3 lines")
	})
}

func TestGroupLabels(t *testing.T) {
	label := "Customer facing edge service"

	t.Run("four one-node groups with long labels in a lane of six all fit and never touch", func(t *testing.T) {
		lane := sixLane("n0", "n1", "n2", "n3", "n4", "n5")
		var groups []storyboard.Group
		for _, id := range []string{"n0", "n1", "n2", "n3"} {
			groups = append(groups, storyboard.Group{Label: label, Nodes: []string{id}})
		}
		tl := compile(t, flowOf([]storyboard.Lane{lane}, groups, storyboard.Chain{"n0", "n1", "n2", "n3", "n4", "n5"}))
		p := tl.PictureAt(tl.Duration())

		var ls []*picture.Text
		for _, it := range p.Items {
			if it.Text != nil && strings.Join(it.Text.Lines, " ") == label {
				ls = append(ls, it.Text)
			}
		}
		require.Len(t, ls, 4)
		for i, l := range ls {
			assert.LessOrEqual(t, len(l.Lines), 2)
			if i > 0 {
				assert.GreaterOrEqual(t, l.TopLeft.X-(ls[i-1].TopLeft.X+ls[i-1].Width), 16.0)
			}
		}
	})

	t.Run("a long label of a group under a fan-in fits", func(t *testing.T) {
		top := sixLane("n0", "n1", "n2", "n3", "n4", "n5")
		low := sixLane("k0", "k1", "k2", "k3", "k4", "k5")
		sb := flowOf([]storyboard.Lane{top, low}, []storyboard.Group{{Label: label, Nodes: []string{"k2"}}},
			storyboard.Chain{"n0", "k0"}, storyboard.Chain{"n1", "k2"}, storyboard.Chain{"n2", "k2"}, storyboard.Chain{"n3", "k2"}, storyboard.Chain{"n4", "k2"}, storyboard.Chain{"n5", "k2"})
		tl := compile(t, sb)

		assert.NotNil(t, text(tl.PictureAt(tl.Duration()), label))
	})

	t.Run("the space above a lane grows for a two-line group label", func(t *testing.T) {
		lanes := []storyboard.Lane{sixLane("a0", "a1"), sixLane("b0", "b1")}
		short := compile(t, flowOf(lanes, []storyboard.Group{{Label: "Jobs", Nodes: []string{"b0"}}}, storyboard.Chain{"a0", "b1"}))
		long := compile(t, flowOf(lanes, []storyboard.Group{{Label: label, Nodes: []string{"b0"}}}, storyboard.Chain{"a0", "b1"}))
		gap := func(tl timeline.Timeline) float64 {
			p := tl.PictureAt(tl.Duration())
			return nodeBox(p, "B0").Min.Y - nodeBox(p, "A0").Max.Y
		}

		l := text(long.PictureAt(long.Duration()), label)
		require.NotNil(t, l)
		require.Len(t, l.Lines, 2)
		assert.Equal(t, l.LineHeight, gap(long)-gap(short))
		assert.Less(t, l.TopLeft.Y+2*l.LineHeight, nodeBox(long.PictureAt(long.Duration()), "B0").Min.Y)
	})

	t.Run("a label that needs a third line over its whole group is rejected naming the label", func(t *testing.T) {
		lane := sixLane("n0", "n1", "n2", "n3", "n4", "n5")
		bad := "Aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm"
		p := onlyProblem(t, flowOf([]storyboard.Lane{lane}, []storyboard.Group{{Label: bad, Nodes: []string{"n1"}}}))

		assert.Equal(t, "scenes[0].groups[0].label", p.Path)
		assert.Contains(t, p.Message, bad)
		assert.Contains(t, p.Message, "more than two lines")
	})

	t.Run("a word wider than its group is rejected naming the word and the label", func(t *testing.T) {
		lane := sixLane("n0", "n1", "n2", "n3", "n4", "n5")
		bad := "Customerfacingedgeservices"
		p := onlyProblem(t, flowOf([]storyboard.Lane{lane}, []storyboard.Group{{Label: "Fine", Nodes: []string{"n0"}}, {Label: bad, Nodes: []string{"n1"}}}))

		assert.Equal(t, "scenes[0].groups[1].label", p.Path)
		assert.Contains(t, p.Message, bad)
		assert.Contains(t, p.Message, "wider than its group")
	})

	t.Run("a label squeezed by arrows above and below on a one-node group is rejected naming the arrows", func(t *testing.T) {
		a, b, c := sixLane("a0", "a1", "a2", "a3", "a4", "a5"), sixLane("b0", "b1", "b2", "b3", "b4", "b5"), sixLane("c0", "c1", "c2", "c3", "c4", "c5")
		var edges []storyboard.Chain
		for i := range 6 {
			edges = append(edges, storyboard.Chain{fmt.Sprintf("a%d", i), "b2"}, storyboard.Chain{"b2", fmt.Sprintf("c%d", i)})
		}
		p := onlyProblem(t, flowOf([]storyboard.Lane{a, b, c}, []storyboard.Group{{Label: "Order reservation pipelines", Nodes: []string{"b2"}}}, edges...))

		assert.Equal(t, "scenes[0].groups[0].label", p.Path)
		assert.Contains(t, p.Message, "arrows")
	})
}

func TestProblemPaths(t *testing.T) {
	long := strings.Repeat("word ", 40)
	flow := func(edit func(*storyboard.Scene)) storyboard.Storyboard {
		sb := flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a", "b"}}, Say: "Fine."})
		sb.Scenes = append([]storyboard.Scene{{Kind: storyboard.Title, Heading: "First"}}, sb.Scenes...)
		edit(&sb.Scenes[1])
		return sb
	}
	scene := func(sc storyboard.Scene) storyboard.Storyboard {
		return storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Title, Heading: "First"}, sc}}
	}
	dense := func() storyboard.Storyboard {
		var lanes []storyboard.Lane
		for _, p := range []string{"a", "b", "c"} {
			lanes = append(lanes, sixLane(p+"0", p+"1", p+"2", p+"3", p+"4", p+"5"))
		}
		var edges []storyboard.Chain
		for i := range 6 {
			for j := range 6 {
				edges = append(edges, storyboard.Chain{fmt.Sprintf("a%d", i), fmt.Sprintf("b%d", j)})
				if i < 3 {
					edges = append(edges, storyboard.Chain{fmt.Sprintf("b%d", i), fmt.Sprintf("c%d", j)})
				}
			}
		}
		return flowOf(lanes, nil, edges...)
	}
	for _, c := range []struct {
		name    string
		sb      storyboard.Storyboard
		path    string
		message string
	}{
		{"a storyboard without scenes", storyboard.Storyboard{}, "scenes", "at least one scene"},
		{"a scene of no known kind", scene(storyboard.Scene{Heading: "?"}), "scenes[1]", "title, flow, points or outro"},
		{"a title heading", scene(storyboard.Scene{Kind: storyboard.Title, Heading: long}), "scenes[1].title", "shorten"},
		{"an outro heading", scene(storyboard.Scene{Kind: storyboard.Outro, Heading: long}), "scenes[1].outro", "shorten"},
		{"a points heading", scene(storyboard.Scene{Kind: storyboard.Points, Heading: long + long, Items: []string{"One"}}), "scenes[1].points", "shorten"},
		{"a flow heading", flow(func(s *storyboard.Scene) { s.Heading = long + long }), "scenes[1].flow", "shorten"},
		{"a title note", scene(storyboard.Scene{Kind: storyboard.Title, Heading: "Hi", Note: long}), "scenes[1].note", "shorten"},
		{"an outro note", scene(storyboard.Scene{Kind: storyboard.Outro, Heading: "Bye", Note: long}), "scenes[1].note", "shorten"},
		{"a caption", flow(func(s *storyboard.Scene) { s.Steps[0].Say = long }), "scenes[1].steps[0].say", "shorten"},
		{"an item", scene(storyboard.Scene{Kind: storyboard.Points, Heading: "P", Items: []string{"One", long}}), "scenes[1].items[1]", "shorten"},
		{"too many items for the screen", scene(storyboard.Scene{Kind: storyboard.Points, Heading: "P", Items: strings.Split(strings.Repeat(prose(90)+"|", 9), "|")[:9]}), "scenes[1]", "fewer items"},
		{"a node label", flow(func(s *storyboard.Scene) { s.Lanes[0].Nodes[1].Label = strings.Repeat("x", 40) }), "scenes[1].lanes[0].b", "shorten"},
		{"a group label", flow(func(s *storyboard.Scene) {
			s.Groups = []storyboard.Group{{Label: strings.Repeat("g", 40), Nodes: []string{"a"}}}
		}), "scenes[1].groups[0].label", "shorten"},
		{"an edge to a missing node", flow(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"b", "nowhere"}) }), "scenes[1].edges[1]", "not in this flow"},
		{"an edge to its own node", flow(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"b", "b"}) }), "scenes[1].edges[1]", "its own node"},
		{"an edge back the other way", flow(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"b", "a"}) }), "scenes[1].edges[1]", "other way"},
		{"an edge that skips a node", flow(func(s *storyboard.Scene) {
			s.Lanes[0].Nodes = append(s.Lanes[0].Nodes, storyboard.Node{ID: "c", Label: "C"})
			s.Edges = append(s.Edges, storyboard.Chain{"a", "c"})
		}), "scenes[1].edges[1]", "neighbouring nodes"},
		{"an edge that skips a lane", flow(func(s *storyboard.Scene) {
			s.Lanes = append(s.Lanes, storyboard.Lane{Nodes: []storyboard.Node{{ID: "m", Label: "M"}}}, storyboard.Lane{Nodes: []storyboard.Node{{ID: "z", Label: "Z"}}})
			s.Edges = append(s.Edges, storyboard.Chain{"a", "z"})
		}), "scenes[1].edges[1]", "adjacent lane"},
		{"a flow too tall for the screen", dense(), "scenes[0]", "lanes[0] and lanes[1]"},
	} {
		t.Run(c.name+" that cannot be laid out is reported at "+c.path, func(t *testing.T) {
			p := onlyProblem(t, c.sb)

			assert.Equal(t, c.path, p.Path)
			assert.Contains(t, p.Message, c.message)
		})
	}
}

func TestItemWrap(t *testing.T) {
	itemLines := func(t *testing.T, item string) []string {
		t.Helper()
		sb := storyboard.Storyboard{Scenes: []storyboard.Scene{{Kind: storyboard.Points, Heading: "P", Items: []string{item}}}}
		tl := compile(t, sb)
		p := tl.PictureAt(tl.Duration())
		for _, it := range p.Items {
			if it.Text != nil && it.Text.Size == 40 {
				return it.Text.Lines
			}
		}
		require.Fail(t, "no item text")
		return nil
	}

	t.Run("an item of seventy characters stays on one line", func(t *testing.T) {
		item := prose(70)
		require.Equal(t, 70, utf8.RuneCountInString(item))
		assert.Equal(t, []string{item}, itemLines(t, item))
	})

	t.Run("an item that needs two lines fills the first line", func(t *testing.T) {
		item := prose(90)
		lines := itemLines(t, item)
		require.Len(t, lines, 2)
		words := strings.Fields(lines[1])
		wider := lines[0] + " " + words[0]
		assert.Greater(t, measurer{}.Advance(picture.Sans, 40, wider), 1688.0)
		assert.LessOrEqual(t, measurer{}.Advance(picture.Sans, 40, lines[0]), 1688.0)
	})

	t.Run("a caption that needs two lines is still balanced", func(t *testing.T) {
		say := prose(90)
		sb := flowWithSteps(storyboard.Step{Focus: []storyboard.Chain{{"a", "b"}}, Say: say})
		tl := compile(t, sb)
		p := tl.PictureAt(tl.Cues()[0].End - 1)
		var caption *picture.Text
		for _, it := range p.Items {
			if it.Text != nil && it.Text.Size == 34 {
				caption = it.Text
			}
		}
		require.NotNil(t, caption)
		require.Len(t, caption.Lines, 2)
		assert.Less(t, measurer{}.Advance(picture.Sans, 34, caption.Lines[0]), 1440.0*0.9)
	})
}
