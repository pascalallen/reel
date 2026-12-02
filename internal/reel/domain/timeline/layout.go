package timeline

import (
	"fmt"
	"math"
	"slices"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const (
	flowInset      = 24.0
	flowLeft       = margin + flowInset
	flowWidth      = safeRight - margin - 2*flowInset
	nodePadX       = 24.0
	nodePadY       = 16.0
	nodeRadius     = 12.0
	minNodeWidth   = 200.0
	maxNodeWidth   = 360.0
	minGapX        = 64.0
	maxGapX        = 128.0
	laneGap        = 96.0
	minBand        = 48.0
	groupPad       = 20.0
	groupRadius    = 16.0
	groupStroke    = 1.5
	groupLabelSize = 20.0
	groupLabelLH   = 26.0
	groupLabelGap  = 8.0
	arrowShort     = 8.0
	cornerRadius   = 12.0
	attachStep     = 24.0
	pairStep       = 16.0
	trackStep      = 16.0
	bandMargin     = 40.0
	labelClearance = 12.0
)

var labelSizes = []float64{28, 24, 22}

type routeKind int

const (
	straight routeKind = iota
	detour
	cross
)

type placedNode struct {
	id    string
	label string
	path  string
	lane  int
	index int
	box   picture.Rect
	text  picture.Text
}

type route struct {
	from, to int
	kind     routeKind
	sx, tx   float64
	offset   float64
	band     int
	track    int
	points   []picture.Point
}

type placedGroup struct {
	source  int
	members []int
	box     picture.Rect
	label   *picture.Text
}

type flowLayout struct {
	nodes  []placedNode
	byID   map[string]int
	routes []route
	groups []placedGroup
}

func (f flowLayout) centreX(n int) float64 {
	b := f.nodes[n].box
	return (b.Min.X + b.Max.X) / 2
}

func layoutFlow(sc storyboard.Scene, si int, m picture.Measurer, areaTop, areaBottom float64) (flowLayout, []storyboard.Problem) {
	f := flowLayout{byID: map[string]int{}}
	lanes := make([][]int, len(sc.Lanes))
	for l, lane := range sc.Lanes {
		for n, nd := range lane.Nodes {
			label := nd.Label
			if label == "" {
				label = nd.ID
			}
			f.byID[nd.ID] = len(f.nodes)
			lanes[l] = append(lanes[l], len(f.nodes))
			f.nodes = append(f.nodes, placedNode{id: nd.ID, label: label, lane: l, index: len(lanes[l]) - 1, path: path(si, fmt.Sprintf("lanes[%d].nodes[%d].label", l, n))})
		}
	}
	if len(f.nodes) == 0 {
		return f, nil
	}
	widestLane := 0
	for _, lane := range lanes {
		widestLane = max(widestLane, len(lane))
	}
	natural := 0.0
	for _, n := range f.nodes {
		natural = max(natural, m.Advance(picture.SansMedium, labelSizes[0], n.label))
	}
	bound := math.Floor((flowWidth - float64(widestLane-1)*minGapX) / float64(widestLane))
	natural = math.Ceil((math.Ceil(natural)+2*nodePadX)/2) * 2
	width := math.Min(math.Max(natural, minNodeWidth), math.Min(maxNodeWidth, math.Floor(bound/2)*2))
	inner := width - 2*nodePadX

	var size float64
	var lines [][]string
	for _, sz := range labelSizes {
		if ls, ok := wrapLabels(f.nodes, m, sz, inner); ok {
			size, lines = sz, ls
			break
		}
	}
	if lines == nil {
		var problems []storyboard.Problem
		smallest := labelSizes[len(labelSizes)-1]
		for _, n := range f.nodes {
			if ls, ok := wrap(m, picture.SansMedium, smallest, inner, 0, n.label); !ok || len(ls) > 2 {
				problems = append(problems, storyboard.Problem{Path: n.path, Message: fmt.Sprintf("the label %q does not fit its node with %d nodes in a lane; shorten it or split its longest word", n.label, widestLane)})
			}
		}
		return f, problems
	}
	lh := math.Round(size * 1.3)
	maxLines := 1
	for _, ls := range lines {
		maxLines = max(maxLines, len(ls))
	}
	height := 2*nodePadY + float64(maxLines)*lh

	gapX := maxGapX
	if widestLane > 1 {
		gapX = math.Floor((flowWidth-float64(widestLane)*width)/float64(widestLane-1)/8) * 8
		gapX = math.Min(math.Max(gapX, minGapX), maxGapX)
	}
	for _, lane := range lanes {
		laneWidth := float64(len(lane))*width + float64(len(lane)-1)*gapX
		x := math.Floor(centreX - laneWidth/2)
		for _, n := range lane {
			f.nodes[n].box = picture.Rect{Min: picture.Point{X: x, Y: 0}, Max: picture.Point{X: x + width, Y: height}, Radius: nodeRadius}
			x += width + gapX
		}
	}

	problems := f.collectRoutes(sc, si)
	if len(problems) > 0 {
		return f, problems
	}
	f.collectGroups(sc)
	tracks := f.attach(len(lanes))

	above := make([]float64, len(lanes))
	below := make([]float64, len(lanes))
	for _, g := range f.groups {
		top, bottom := len(lanes), -1
		for _, n := range g.members {
			top = min(top, f.nodes[n].lane)
			bottom = max(bottom, f.nodes[n].lane)
		}
		need := groupPad
		if g.label != nil {
			need += groupLabelGap + groupLabelLH
		}
		above[top] = max(above[top], need)
		below[bottom] = max(below[bottom], groupPad)
	}
	band := func(b int) float64 {
		if tracks[b] == 0 {
			return 0
		}
		return float64(tracks[b]-1)*trackStep + 2*bandMargin
	}
	gaps := make([]float64, len(lanes))
	block := above[0] + float64(len(lanes))*height
	for l := 0; l+1 < len(lanes); l++ {
		gaps[l] = max(laneGap, below[l]+max(band(l), minBand)+above[l+1])
		block += gaps[l]
	}
	last := len(lanes) - 1
	block += below[last] + band(last)
	if block > areaBottom-areaTop {
		return f, []storyboard.Problem{{Path: path(si, "lanes"), Message: "the flow is too tall for the screen; use fewer lanes, shorter labels or a shorter heading"}}
	}
	laneTop := make([]float64, len(lanes))
	y := areaTop + math.Floor((areaBottom-areaTop-block)/2) + above[0]
	for l := range lanes {
		laneTop[l] = y
		y += height + gaps[l]
	}
	mids := make([]float64, len(lanes))
	for b := range lanes {
		start := laneTop[b] + height + below[b]
		if b < last {
			mids[b] = math.Floor((start + laneTop[b+1] - above[b+1]) / 2)
		} else {
			mids[b] = start + math.Floor(band(b)/2)
		}
	}
	for i := range f.nodes {
		n := &f.nodes[i]
		n.box.Min.Y = laneTop[n.lane]
		n.box.Max.Y = laneTop[n.lane] + height
		ls := lines[i]
		n.text = picture.Text{
			TopLeft:    picture.Point{X: n.box.Min.X + nodePadX, Y: n.box.Min.Y + math.Floor((height-float64(len(ls))*lh)/2)},
			Width:      inner,
			Lines:      ls,
			Font:       picture.SansMedium,
			Size:       size,
			LineHeight: lh,
			Align:      picture.Centre,
		}
	}
	for i := range f.routes {
		r := &f.routes[i]
		trackY := mids[r.band] + trackStep/2*float64(2*r.track-tracks[r.band]+1)
		r.points = f.path(*r, trackY)
	}
	return f, f.placeGroups(sc, si, m)
}

func wrapLabels(nodes []placedNode, m picture.Measurer, size, width float64) ([][]string, bool) {
	out := make([][]string, len(nodes))
	for i, n := range nodes {
		ls, ok := wrap(m, picture.SansMedium, size, width, 0, n.label)
		if !ok || len(ls) > 2 {
			return nil, false
		}
		out[i] = ls
	}
	return out, true
}

func (f *flowLayout) collectRoutes(sc storyboard.Scene, si int) []storyboard.Problem {
	var problems []storyboard.Problem
	seen := map[[2]int]bool{}
	for j, chain := range sc.Edges {
		p := path(si, fmt.Sprintf("edges[%d]", j))
		for _, e := range chain.Edges() {
			a, okA := f.byID[e.From]
			b, okB := f.byID[e.To]
			switch {
			case !okA || !okB:
				problems = append(problems, storyboard.Problem{Path: p, Message: fmt.Sprintf("the edge %s>%s names a node that is not in this flow", e.From, e.To)})
				continue
			case a == b:
				problems = append(problems, storyboard.Problem{Path: p, Message: fmt.Sprintf("the edge %s>%s points at its own node", e.From, e.To)})
				continue
			}
			la, lb := f.nodes[a].lane, f.nodes[b].lane
			if la-lb > 1 || lb-la > 1 {
				problems = append(problems, storyboard.Problem{Path: p, Message: fmt.Sprintf("the edge %s>%s skips a lane; join nodes in the same or an adjacent lane", e.From, e.To)})
				continue
			}
			if seen[[2]int{a, b}] {
				continue
			}
			seen[[2]int{a, b}] = true
			r := route{from: a, to: b, kind: cross, band: min(la, lb)}
			if la == lb {
				r.kind = detour
				r.band = la
				if d := f.nodes[a].index - f.nodes[b].index; d == 1 || d == -1 {
					r.kind = straight
				}
			}
			f.routes = append(f.routes, r)
		}
	}
	return problems
}

func (f *flowLayout) collectGroups(sc storyboard.Scene) {
	for j, g := range sc.Groups {
		var members []int
		for _, id := range g.Nodes {
			if n, ok := f.byID[id]; ok && !slices.Contains(members, n) {
				members = append(members, n)
			}
		}
		if len(members) == 0 {
			continue
		}
		pg := placedGroup{source: j, members: members}
		if g.Label != "" {
			pg.label = &picture.Text{Lines: []string{g.Label}}
		}
		f.groups = append(f.groups, pg)
	}
}

type side int

const (
	top side = iota
	bottom
)

type attachment struct {
	route  int
	source bool
	other  float64
}

func (f *flowLayout) attach(lanes int) []int {
	pairs := map[[2]int][]int{}
	var pairOrder [][2]int
	ends := map[[2]int][]attachment{}
	for i, r := range f.routes {
		if r.kind == straight {
			key := [2]int{min(r.from, r.to), max(r.from, r.to)}
			if _, ok := pairs[key]; !ok {
				pairOrder = append(pairOrder, key)
			}
			pairs[key] = append(pairs[key], i)
			continue
		}
		fromSide, toSide := bottom, top
		switch {
		case r.kind == detour:
			toSide = bottom
		case f.nodes[r.from].lane > f.nodes[r.to].lane:
			fromSide, toSide = top, bottom
		}
		fk := [2]int{r.from, int(fromSide)}
		tk := [2]int{r.to, int(toSide)}
		ends[fk] = append(ends[fk], attachment{route: i, source: true, other: f.centreX(r.to)})
		ends[tk] = append(ends[tk], attachment{route: i, source: false, other: f.centreX(r.from)})
	}
	for _, key := range pairOrder {
		rs := pairs[key]
		for j, i := range rs {
			f.routes[i].offset = pairStep / 2 * float64(2*j-len(rs)+1)
		}
	}
	for key, as := range ends {
		slices.SortFunc(as, func(a, b attachment) int {
			if a.other != b.other {
				if a.other < b.other {
					return -1
				}
				return 1
			}
			return a.route - b.route
		})
		c := f.centreX(key[0])
		first, last := -1, -1
		for j, a := range as {
			if math.Abs(a.other-c) < 1 {
				if first < 0 {
					first = j
				}
				last = j
			}
		}
		anchor := float64(len(as)-1) / 2
		if first >= 0 {
			anchor = float64(first+last) / 2
		}
		for j, a := range as {
			x := c + attachStep*(float64(j)-anchor)
			if a.source {
				f.routes[a.route].sx = x
			} else {
				f.routes[a.route].tx = x
			}
		}
	}
	tracks := make([]int, lanes)
	for b := 0; b < lanes; b++ {
		var in []int
		for i, r := range f.routes {
			if r.kind != straight && r.band == b && r.sx != r.tx {
				in = append(in, i)
			}
		}
		slices.SortFunc(in, func(i, j int) int {
			li, lj := min(f.routes[i].sx, f.routes[i].tx), min(f.routes[j].sx, f.routes[j].tx)
			if li != lj {
				if li < lj {
					return -1
				}
				return 1
			}
			return i - j
		})
		var trackEnds []float64
		for _, i := range in {
			lo, hi := min(f.routes[i].sx, f.routes[i].tx), max(f.routes[i].sx, f.routes[i].tx)
			t := slices.IndexFunc(trackEnds, func(end float64) bool { return end+trackStep <= lo })
			if t < 0 {
				t = len(trackEnds)
				trackEnds = append(trackEnds, hi)
			} else {
				trackEnds[t] = hi
			}
			f.routes[i].track = t
		}
		tracks[b] = len(trackEnds)
	}
	return tracks
}

func (f flowLayout) path(r route, trackY float64) []picture.Point {
	a, b := f.nodes[r.from].box, f.nodes[r.to].box
	if r.kind == straight {
		y := math.Floor((a.Min.Y+a.Max.Y)/2) + r.offset
		if f.nodes[r.from].index < f.nodes[r.to].index {
			return []picture.Point{{X: a.Max.X, Y: y}, {X: b.Min.X - arrowShort, Y: y}}
		}
		return []picture.Point{{X: a.Min.X, Y: y}, {X: b.Max.X + arrowShort, Y: y}}
	}
	sy, ty := a.Max.Y, b.Min.Y-arrowShort
	switch {
	case r.kind == detour:
		ty = b.Max.Y + arrowShort
	case f.nodes[r.from].lane > f.nodes[r.to].lane:
		sy, ty = a.Min.Y, b.Max.Y+arrowShort
	}
	if r.sx == r.tx {
		return []picture.Point{{X: r.sx, Y: sy}, {X: r.tx, Y: ty}}
	}
	return []picture.Point{{X: r.sx, Y: sy}, {X: r.sx, Y: trackY}, {X: r.tx, Y: trackY}, {X: r.tx, Y: ty}}
}

type span struct {
	lo, hi float64
}

func (f *flowLayout) placeGroups(sc storyboard.Scene, si int, m picture.Measurer) []storyboard.Problem {
	var problems []storyboard.Problem
	var placed []picture.Rect
	for g := range f.groups {
		pg := &f.groups[g]
		j := pg.source
		sg := sc.Groups[j]
		box := f.nodes[pg.members[0]].box
		for _, n := range pg.members[1:] {
			b := f.nodes[n].box
			box.Min.X, box.Min.Y = min(box.Min.X, b.Min.X), min(box.Min.Y, b.Min.Y)
			box.Max.X, box.Max.Y = max(box.Max.X, b.Max.X), max(box.Max.Y, b.Max.Y)
		}
		pg.box = picture.Rect{
			Min:         picture.Point{X: box.Min.X - groupPad, Y: box.Min.Y - groupPad},
			Max:         picture.Point{X: box.Max.X + groupPad, Y: box.Max.Y + groupPad},
			Radius:      groupRadius,
			StrokeWidth: groupStroke,
			Dash:        []float64{8, 6},
		}
		if pg.label == nil {
			continue
		}
		w := math.Ceil(m.Advance(picture.SansMedium, groupLabelSize, sg.Label))
		y := pg.box.Min.Y - groupLabelGap - groupLabelLH
		x, ok := f.labelX(pg.box, w, y, placed)
		if !ok {
			problems = append(problems, storyboard.Problem{Path: path(si, fmt.Sprintf("groups[%d].label", j)), Message: fmt.Sprintf("the group label %q has no room clear of the arrows above its group; shorten it", sg.Label)})
			continue
		}
		pg.label = &picture.Text{TopLeft: picture.Point{X: x, Y: y}, Width: w, Lines: []string{sg.Label}, Font: picture.SansMedium, Size: groupLabelSize, LineHeight: groupLabelLH, Align: picture.Start}
		placed = append(placed, picture.Rect{Min: picture.Point{X: x, Y: y}, Max: picture.Point{X: x + w, Y: y + groupLabelLH}})
	}
	return problems
}

func (f flowLayout) labelX(box picture.Rect, w, y float64, placed []picture.Rect) (float64, bool) {
	var forbidden []span
	lo, hi := y-4, y+groupLabelLH+4
	for _, r := range f.routes {
		for k := 1; k < len(r.points); k++ {
			p, q := r.points[k-1], r.points[k]
			if max(p.Y, q.Y) < lo || min(p.Y, q.Y) > hi {
				continue
			}
			forbidden = append(forbidden, span{lo: min(p.X, q.X) - labelClearance, hi: max(p.X, q.X) + labelClearance})
		}
	}
	for _, r := range placed {
		if r.Max.Y < lo || r.Min.Y > hi {
			continue
		}
		forbidden = append(forbidden, span{lo: r.Min.X - 16, hi: r.Max.X + 16})
	}
	lo = max(margin, min(box.Min.X, box.Max.X-w))
	hi = min(safeRight, max(box.Max.X, box.Min.X+w)) - w
	candidates := []float64{box.Min.X, lo, hi}
	for _, s := range forbidden {
		candidates = append(candidates, math.Ceil(s.hi))
	}
	slices.Sort(candidates[1:])
	for _, x := range candidates {
		if x < lo || x > hi {
			continue
		}
		clear := true
		for _, s := range forbidden {
			if x < s.hi && x+w > s.lo {
				clear = false
				break
			}
		}
		if clear {
			return x, true
		}
	}
	return 0, false
}
