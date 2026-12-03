package timeline_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
)

type edge struct{ from, to string }

type flowCase struct {
	name   string
	lanes  [][]string
	edges  []edge
	groups []storyboard.Group
}

func (c flowCase) storyboard() storyboard.Storyboard {
	var lanes []storyboard.Lane
	var focus []storyboard.Chain
	for _, lane := range c.lanes {
		var l storyboard.Lane
		for _, id := range lane {
			l.Nodes = append(l.Nodes, storyboard.Node{ID: id, Label: "Node " + id})
			focus = append(focus, storyboard.Chain{id})
		}
		lanes = append(lanes, l)
	}
	var chains []storyboard.Chain
	for _, e := range c.edges {
		chains = append(chains, storyboard.Chain{e.from, e.to})
	}
	return storyboard.Storyboard{Video: "routing", Theme: storyboard.Ink, Scenes: []storyboard.Scene{{
		Kind:    storyboard.Flow,
		Heading: "Routing",
		Lanes:   lanes,
		Groups:  c.groups,
		Edges:   chains,
		Steps:   []storyboard.Step{{Focus: focus, Say: "Everything at once."}},
	}}}
}

func laneIDs(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}

func subsets(ids []string) [][]string {
	var out [][]string
	for mask := 1; mask < 1<<len(ids); mask++ {
		var s []string
		for i, id := range ids {
			if mask&(1<<i) != 0 {
				s = append(s, id)
			}
		}
		out = append(out, s)
	}
	return out
}

func fanCases() []flowCase {
	var out []flowCase
	for n0 := 1; n0 <= 6; n0++ {
		for n1 := 1; n1 <= 6; n1++ {
			top, low := laneIDs("a", n0), laneIDs("b", n1)
			lanes := [][]string{top, low}
			for _, hubs := range [][]string{top, low} {
				others := low
				if hubs[0][0] == 'b' {
					others = top
				}
				for _, h := range hubs {
					for _, s := range subsets(others) {
						var out1, in1 []edge
						for _, o := range s {
							out1 = append(out1, edge{h, o})
							in1 = append(in1, edge{o, h})
						}
						out = append(out,
							flowCase{name: fmt.Sprintf("fan out %s>%v", h, s), lanes: lanes, edges: out1},
							flowCase{name: fmt.Sprintf("fan in %v>%s", s, h), lanes: lanes, edges: in1},
						)
					}
				}
			}
		}
	}
	for n0 := 2; n0 <= 4; n0++ {
		for n1 := 1; n1 <= 4; n1++ {
			top, low := laneIDs("a", n0), laneIDs("b", n1)
			for i := 0; i < n0; i++ {
				for j := i + 1; j < n0; j++ {
					for _, s1 := range subsets(low) {
						for _, s2 := range subsets(low) {
							var es []edge
							for _, o := range s1 {
								es = append(es, edge{top[i], o})
							}
							for _, o := range s2 {
								es = append(es, edge{o, top[j]})
							}
							out = append(out, flowCase{name: fmt.Sprintf("two hubs %s>%v %v>%s", top[i], s1, s2, top[j]), lanes: [][]string{top, low}, edges: es})
						}
					}
				}
			}
		}
	}
	return out
}

func randomCases(n int) []flowCase {
	rng := rand.New(rand.NewPCG(7, 11))
	labels := []string{"Edge", "Core services", "Customer facing edge service", "Storage and queues", "Jobs"}
	var out []flowCase
	for k := 0; k < n; k++ {
		laneCount := 2 + rng.IntN(2)
		var lanes [][]string
		for l := 0; l < laneCount; l++ {
			lanes = append(lanes, laneIDs(string(rune('a'+l)), 1+rng.IntN(6)))
		}
		var es []edge
		for l, lane := range lanes {
			for i := 0; i+1 < len(lane); i++ {
				switch rng.IntN(3) {
				case 0:
					es = append(es, edge{lane[i], lane[i+1]})
				case 1:
					es = append(es, edge{lane[i+1], lane[i]})
				}
			}
			if l+1 < len(lanes) {
				density := 0.15 + rng.Float64()*0.35
				for _, u := range lane {
					for _, v := range lanes[l+1] {
						if rng.Float64() < density {
							if rng.IntN(2) == 0 {
								es = append(es, edge{u, v})
							} else {
								es = append(es, edge{v, u})
							}
						}
					}
				}
			}
		}
		var groups []storyboard.Group
		for _, lane := range lanes {
			if len(groups) >= storyboard.MaxGroups || rng.IntN(2) == 0 {
				continue
			}
			start := rng.IntN(len(lane))
			end := start + 1 + rng.IntN(len(lane)-start)
			groups = append(groups, storyboard.Group{Label: labels[rng.IntN(len(labels))], Nodes: slices.Clone(lane[start:end])})
		}
		out = append(out, flowCase{name: fmt.Sprintf("random %d", k), lanes: lanes, edges: es, groups: groups})
	}
	return out
}

type placed struct {
	id   string
	lane int
	idx  int
	box  picture.Rect
}

type routed struct {
	edge
	points []picture.Point
}

func locate(c flowCase, p picture.Picture) map[string]placed {
	out := map[string]placed{}
	for l, lane := range c.lanes {
		for i, id := range lane {
			if b := nodeBox(p, "Node "+id); b != nil {
				out[id] = placed{id: id, lane: l, idx: i, box: *b}
			}
		}
	}
	return out
}

func onSide(pt picture.Point, b picture.Rect, d float64) (string, float64, bool) {
	switch {
	case pt.Y == b.Min.Y-d && pt.X > b.Min.X && pt.X < b.Max.X:
		return "top", pt.X, true
	case pt.Y == b.Max.Y+d && pt.X > b.Min.X && pt.X < b.Max.X:
		return "bottom", pt.X, true
	case pt.X == b.Min.X-d && pt.Y > b.Min.Y && pt.Y < b.Max.Y:
		return "left", pt.Y, true
	case pt.X == b.Max.X+d && pt.Y > b.Min.Y && pt.Y < b.Max.Y:
		return "right", pt.Y, true
	}
	return "", 0, false
}

func match(t *testing.T, c flowCase, nodes map[string]placed, as []picture.Arrow) []routed {
	t.Helper()
	var out []routed
	used := map[int]bool{}
	for _, e := range c.edges {
		if slices.ContainsFunc(out, func(r routed) bool { return r.edge == e }) {
			continue
		}
		from, to := nodes[e.from], nodes[e.to]
		found := false
		for i, a := range as {
			if used[i] {
				continue
			}
			_, _, okS := onSide(a.Points[0], from.box, 0)
			_, _, okT := onSide(a.Points[len(a.Points)-1], to.box, 8)
			if okS && okT {
				used[i] = true
				out = append(out, routed{edge: e, points: a.Points})
				found = true
				break
			}
		}
		require.True(t, found, "%s: no arrow starts on %s's side and ends 8 px short of %s's side", c.name, e.from, e.to)
	}
	require.Len(t, out, len(as), "%s: every arrow belongs to one edge", c.name)
	return out
}

func properCross(p, q, r, s picture.Point) bool {
	if (p.X == q.X) == (r.X == s.X) {
		return false
	}
	if p.X != q.X {
		p, q, r, s = r, s, p, q
	}
	x, y := p.X, r.Y
	return x > math.Min(r.X, s.X) && x < math.Max(r.X, s.X) && y > math.Min(p.Y, q.Y) && y < math.Max(p.Y, q.Y)
}

func crossings(a, b []picture.Point) int {
	n := 0
	for i := 1; i < len(a); i++ {
		for j := 1; j < len(b); j++ {
			if properCross(a[i-1], a[i], b[j-1], b[j]) {
				n++
			}
		}
	}
	return n
}

func sharedRun(p, q, r, s picture.Point) float64 {
	switch {
	case p.X == q.X && r.X == s.X && p.X == r.X:
		return math.Min(math.Max(p.Y, q.Y), math.Max(r.Y, s.Y)) - math.Max(math.Min(p.Y, q.Y), math.Min(r.Y, s.Y))
	case p.Y == q.Y && r.Y == s.Y && p.Y == r.Y:
		return math.Min(math.Max(p.X, q.X), math.Max(r.X, s.X)) - math.Max(math.Min(p.X, q.X), math.Min(r.X, s.X))
	}
	return 0
}

func swapped(nodes map[string]placed, a, b edge) bool {
	ends := func(e edge) (placed, placed, bool) {
		f, t := nodes[e.from], nodes[e.to]
		if f.lane == t.lane {
			return f, t, false
		}
		if f.lane > t.lane {
			f, t = t, f
		}
		return f, t, true
	}
	ua, la, okA := ends(a)
	ub, lb, okB := ends(b)
	if !okA || !okB || ua.lane != ub.lane {
		return false
	}
	return (ua.idx < ub.idx && la.idx > lb.idx) || (ua.idx > ub.idx && la.idx < lb.idx)
}

func tooTall(err error) bool {
	var invalid *storyboard.Invalid
	return errors.As(err, &invalid) && len(invalid.Problems) == 1 && invalid.Problems[0].Path == "scenes[0]" && strings.Contains(invalid.Problems[0].Message, "too tall") && strings.Contains(invalid.Problems[0].Message, "rows")
}

func checkRouting(t *testing.T, c flowCase, refused *int) bool {
	t.Helper()
	tl, err := timeline.Compile(c.storyboard(), measurer{})
	if refused != nil && tooTall(err) {
		*refused++
		return true
	}
	if !assert.NoError(t, err, c.name) {
		return false
	}
	p := tl.PictureAt(tl.Duration())
	nodes := locate(c, p)
	require.Len(t, nodes, func() int {
		n := 0
		for _, l := range c.lanes {
			n += len(l)
		}
		return n
	}(), c.name)
	rs := match(t, c, nodes, arrows(p))
	var texts []picture.Rect
	var outlines []picture.Rect
	for _, it := range p.Items {
		if it.Text != nil {
			texts = append(texts, textBoxesOf(it.Text)...)
		}
		if it.Rect != nil && it.Rect.Dash != nil {
			outlines = append(outlines, *it.Rect)
		}
	}
	ok := true
	fail := func(format string, args ...any) {
		ok = false
		t.Errorf(c.name+": "+format, args...)
	}
	attach := map[string][]float64{}
	for _, r := range rs {
		from, to := nodes[r.from], nodes[r.to]
		for k := 1; k < len(r.points); k++ {
			a, b := r.points[k-1], r.points[k]
			if a.X != b.X && a.Y != b.Y {
				fail("arrow %v runs diagonally", r.edge)
			}
			for id, n := range nodes {
				if id != r.from && id != r.to && crosses(a, b, n.box) {
					fail("arrow %v passes through node %s", r.edge, id)
				}
			}
			for _, tx := range texts {
				if crosses(a, b, picture.Rect{Min: picture.Point{X: tx.Min.X - 2, Y: tx.Min.Y - 2}, Max: picture.Point{X: tx.Max.X + 2, Y: tx.Max.Y + 2}}) {
					fail("arrow %v passes through a label at %v", r.edge, tx)
				}
			}
			if a.Y == b.Y && from.lane != to.lane {
				for _, g := range outlines {
					if a.Y > g.Min.Y-8 && a.Y < g.Max.Y+8 && math.Max(a.X, b.X) > g.Min.X && math.Min(a.X, b.X) < g.Max.X {
						fail("the horizontal run of %v at y=%v touches a group outline", r.edge, a.Y)
					}
				}
			}
		}
		last, prev := r.points[len(r.points)-1], r.points[len(r.points)-2]
		side, _, _ := onSide(last, to.box, 8)
		switch side {
		case "top":
			if !(prev.X == last.X && prev.Y < last.Y) {
				fail("arrow %v does not enter the top of %s straight down", r.edge, r.to)
			}
		case "bottom":
			if !(prev.X == last.X && prev.Y > last.Y) {
				fail("arrow %v does not enter the bottom of %s straight up", r.edge, r.to)
			}
		case "left", "right":
			if prev.Y != last.Y {
				fail("arrow %v does not enter the side of %s level", r.edge, r.to)
			}
		}
		box := headBox(picture.Arrow{Points: r.points})
		for _, g := range outlines {
			if onOutline(box, g) {
				fail("the head of %v sits on the group outline %+v", r.edge, g)
			}
		}
		s, at, _ := onSide(r.points[0], from.box, 0)
		attach[r.from+" "+s] = append(attach[r.from+" "+s], at)
		s, at, _ = onSide(last, to.box, 8)
		attach[r.to+" "+s] = append(attach[r.to+" "+s], at)
	}
	for key, xs := range attach {
		var id, side string
		fmt.Sscan(key, &id, &side)
		b := nodes[id].box
		lo, hi := b.Min.X, b.Max.X
		if side == "left" || side == "right" {
			lo, hi = b.Min.Y, b.Max.Y
		}
		slices.Sort(xs)
		for i, x := range xs {
			if x-lo < 12 || hi-x < 12 {
				fail("an attachment on the %s of %s is %v px from a corner", side, id, math.Min(x-lo, hi-x))
			}
			if i > 0 && x-xs[i-1] < 16 {
				fail("two attachments on the %s of %s are %v px apart", side, id, x-xs[i-1])
			}
		}
	}
	for i := range rs {
		for j := i + 1; j < len(rs); j++ {
			a, b := rs[i], rs[j]
			for k := 1; k < len(a.points); k++ {
				for l := 1; l < len(b.points); l++ {
					p, q, r, s := a.points[k-1], a.points[k], b.points[l-1], b.points[l]
					if d := sharedRun(p, q, r, s); d > 12 {
						fail("arrows %v and %v run on top of each other for %v px", a.edge, b.edge, d)
					}
					if p.Y == q.Y && r.Y == s.Y && p.Y == r.Y && nodes[a.from].lane != nodes[a.to].lane && nodes[b.from].lane != nodes[b.to].lane {
						if apart := math.Max(math.Min(p.X, q.X), math.Min(r.X, s.X)) - math.Min(math.Max(p.X, q.X), math.Max(r.X, s.X)); apart < 24 {
							fail("arrows %v and %v share a row only %v px apart", a.edge, b.edge, apart)
						}
					}
				}
			}
			n := crossings(a.points, b.points)
			switch {
			case swapped(nodes, a.edge, b.edge) && n != 1:
				fail("arrows %v and %v swap sides and cross %d times, not once", a.edge, b.edge, n)
			case !swapped(nodes, a.edge, b.edge) && n != 0:
				fail("arrows %v and %v cross %d times though their order allows none", a.edge, b.edge, n)
			}
		}
	}
	for i := range outlines {
		for j := i + 1; j < len(outlines); j++ {
			if overlap(outlines[i], outlines[j]) {
				fail("two group outlines overlap")
			}
		}
	}
	for i := range texts {
		for j := i + 1; j < len(texts); j++ {
			if overlap(texts[i], texts[j]) {
				fail("two labels touch: %v and %v", texts[i], texts[j])
			}
		}
	}
	return ok
}

func textBoxesOf(t *picture.Text) []picture.Rect {
	var out []picture.Rect
	m := measurer{}
	for i, l := range t.Lines {
		w := m.Advance(t.Font, t.Size, l)
		x := t.TopLeft.X
		switch t.Align {
		case picture.Centre:
			x += (t.Width - w) / 2
		case picture.End:
			x += t.Width - w
		}
		y := t.TopLeft.Y + float64(i)*t.LineHeight + (t.LineHeight-t.Size)/2
		out = append(out, picture.Rect{Min: picture.Point{X: x, Y: y}, Max: picture.Point{X: x + w, Y: y + t.Size}})
	}
	return out
}

func TestRoutingProperties(t *testing.T) {
	t.Run("every fan-out, fan-in and two-node pattern between two lanes routes cleanly", func(t *testing.T) {
		failed := 0
		cases := fanCases()
		for _, c := range cases {
			if !checkRouting(t, c, nil) {
				failed++
				if failed > 5 {
					t.Fatalf("stopping after %d failing cases of %d", failed, len(cases))
				}
			}
		}
	})

	t.Run("a seeded sample of denser legal flows over two and three lanes routes cleanly", func(t *testing.T) {
		failed, refused := 0, 0
		cases := randomCases(400)
		for _, c := range cases {
			if !checkRouting(t, c, &refused) {
				failed++
				if failed > 5 {
					t.Fatalf("stopping after %d failing cases", failed)
				}
			}
		}
		assert.LessOrEqual(t, refused, len(cases)/50, "only the busiest flows may be refused as too tall")
	})
}
