package timeline

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const (
	flowInset      = 24.0
	flowWidth      = safeRight - margin - 2*flowInset
	nodePadX       = 24.0
	nodePadY       = 16.0
	nodeRadius     = 12.0
	minNodeWidth   = 200.0
	maxNodeWidth   = 360.0
	minGapX        = 64.0
	maxGapX        = 128.0
	groupPad       = 20.0
	groupRadius    = 16.0
	groupStroke    = 1.5
	groupLabelSize = 20.0
	groupLabelLH   = 26.0
	groupLabelGap  = 8.0
	arrowShort     = 8.0
	cornerRadius   = 12.0
	column         = 24.0
	columnShift    = 6.0
	columnInset    = 18.0
	runClearance   = 24.0
	labelClearance = 12.0
	headLength     = 18.0
	headClear      = 12.0
	arrowPad       = headLength + arrowShort + headClear
)

type labelFit struct {
	size  float64
	lines int
}

var labelFits = []labelFit{{28, 2}, {24, 2}, {22, 2}, {22, 3}}

type spacing struct {
	track, margin, lane float64
}

var spacings = []spacing{{track: 16, margin: 32, lane: 96}, {track: 12, margin: 16, lane: 64}}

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
	from, to   int
	level      bool
	gap        int
	upper      int
	lower      int
	upLine     int
	lowLine    int
	ux, lx     float64
	track      int
	horizontal bool
	points     []picture.Point
}

type placedGroup struct {
	source   int
	members  []int
	lane     int
	lo, hi   float64
	below    bool
	squeezed bool
	padTop   float64
	padBot   float64
	x, w     float64
	lines    []string
	box      picture.Rect
	label    *picture.Text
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
		for _, nd := range lane.Nodes {
			label := nd.Label
			if label == "" {
				label = nd.ID
			}
			f.byID[nd.ID] = len(f.nodes)
			lanes[l] = append(lanes[l], len(f.nodes))
			f.nodes = append(f.nodes, placedNode{id: nd.ID, label: label, lane: l, index: len(lanes[l]) - 1, path: path(si, fmt.Sprintf("lanes[%d].%s", l, nd.ID))})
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
		natural = max(natural, m.Advance(picture.SansMedium, labelFits[0].size, n.label))
	}
	bound := math.Floor((flowWidth - float64(widestLane-1)*minGapX) / float64(widestLane))
	natural = math.Ceil((math.Ceil(natural)+2*nodePadX)/2) * 2
	width := math.Min(math.Max(natural, minNodeWidth), math.Min(maxNodeWidth, math.Floor(bound/2)*2))
	inner := width - 2*nodePadX

	var size float64
	var lines [][]string
	for _, lf := range labelFits {
		if ls, ok := fitLabels(f.nodes, m, lf, inner); ok {
			size, lines = lf.size, ls
			break
		}
	}
	if lines == nil {
		return f, labelProblems(f.nodes, m, inner, widestLane)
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

	if problems := f.collectRoutes(sc, si); len(problems) > 0 {
		return f, problems
	}
	f.collectGroups(sc)
	f.padGroups()
	f.attach(f.labelSides(sc))
	levels := f.order(len(lanes))
	if problems := f.fitGroupLabels(sc, si, m); len(problems) > 0 {
		return f, problems
	}

	above := make([]float64, len(lanes))
	below := make([]float64, len(lanes))
	for _, g := range f.groups {
		extra := 0.0
		if len(g.lines) > 0 {
			extra = groupLabelGap + float64(len(g.lines))*groupLabelLH
		}
		top, bottom := g.padTop, g.padBot
		if g.below {
			bottom += extra
		} else {
			top += extra
		}
		above[g.lane] = max(above[g.lane], top)
		below[g.lane] = max(below[g.lane], bottom)
	}
	last := len(lanes) - 1
	var sp spacing
	var gaps []float64
	var block float64
	fits := false
	for _, sp = range spacings {
		gaps = make([]float64, len(lanes))
		block = above[0] + float64(len(lanes))*height + below[last]
		for l := 0; l < last; l++ {
			band := 0.0
			if levels[l] > 0 {
				band = float64(levels[l]-1)*sp.track + 2*sp.margin
			}
			gaps[l] = max(sp.lane, below[l]+band+above[l+1])
			block += gaps[l]
		}
		if block <= areaBottom-areaTop {
			fits = true
			break
		}
	}
	if !fits {
		tall := tallness{over: block - (areaBottom - areaTop), levels: levels, track: sp.track, above: above, below: below, tallLane: -1}
		if maxLines > 2 {
			tall.lineHeight = lh
			for i, ls := range lines {
				if len(ls) > 2 {
					tall.tallLane = f.nodes[i].lane
					break
				}
			}
		}
		return f, []storyboard.Problem{{Path: path(si, ""), Message: tall.message()}}
	}
	laneTop := make([]float64, len(lanes))
	y := areaTop + math.Floor((areaBottom-areaTop-block)/2) + above[0]
	for l := range lanes {
		laneTop[l] = y
		y += height + gaps[l]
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
		var trackY float64
		if r.horizontal {
			start := laneTop[r.gap] + height + below[r.gap]
			end := laneTop[r.gap+1] - above[r.gap+1]
			mid := math.Floor((start + end) / 2)
			trackY = mid + sp.track*float64(r.track) - sp.track/2*float64(levels[r.gap]-1)
		}
		r.points = f.path(*r, trackY)
	}
	f.placeGroups()
	return f, nil
}

func labelProblems(nodes []placedNode, m picture.Measurer, inner float64, widestLane int) []storyboard.Problem {
	var problems []storyboard.Problem
	last := labelFits[len(labelFits)-1]
	for _, n := range nodes {
		_, err := fit(m, picture.SansMedium, last.size, inner, last.lines, n.label)
		switch {
		case err == nil:
		case err.word != "":
			problems = append(problems, storyboard.Problem{Path: n.path, Message: fmt.Sprintf("the word %q in the label %q is wider than a node in a lane of %d; shorten that word or break it with a space", err.word, n.label, widestLane)})
		default:
			problems = append(problems, storyboard.Problem{Path: n.path, Message: fmt.Sprintf("the label %q needs more than %d lines in a node in a lane of %d; shorten it", n.label, last.lines, widestLane)})
		}
	}
	return problems
}

type tallness struct {
	over       float64
	levels     []int
	track      float64
	above      []float64
	below      []float64
	lineHeight float64
	tallLane   int
}

func (t tallness) message() string {
	advice, best := "use fewer lanes or a shorter heading", 0.0
	for g, n := range t.levels {
		if save := float64(n-1) * t.track; n > 1 && save > best {
			best = save
			advice = fmt.Sprintf("draw fewer arrows between lanes[%d] and lanes[%d], which need %d rows", g, g+1, n)
		}
	}
	for l := range t.above {
		if save := t.above[l] + t.below[l] - 2*groupPad - groupLabelGap - groupLabelLH; save > best {
			best = save
			advice = fmt.Sprintf("shorten the group labels in lanes[%d] so each fits on one line", l)
		}
	}
	if t.tallLane >= 0 && t.lineHeight*float64(len(t.above)) > best {
		advice = fmt.Sprintf("shorten the node labels in lanes[%d] so none needs three lines", t.tallLane)
	}
	return fmt.Sprintf("the flow is %.0f px too tall for the screen; %s", math.Ceil(t.over), advice)
}

func fitLabels(nodes []placedNode, m picture.Measurer, lf labelFit, width float64) ([][]string, bool) {
	out := make([][]string, len(nodes))
	for i, n := range nodes {
		ls, err := fit(m, picture.SansMedium, lf.size, width, lf.lines, n.label)
		if err != nil {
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
		for _, e := range chain.Edges() {
			a, okA := f.byID[e.From]
			b, okB := f.byID[e.To]
			reason := ""
			switch {
			case !okA || !okB:
				reason = "it names a node that is not in this flow"
			case a == b:
				reason = "it points at its own node"
			case f.nodes[a].lane-f.nodes[b].lane > 1 || f.nodes[b].lane-f.nodes[a].lane > 1:
				reason = "an edge joins nodes in the same or an adjacent lane only"
			case f.nodes[a].lane == f.nodes[b].lane && f.nodes[a].index-f.nodes[b].index != 1 && f.nodes[b].index-f.nodes[a].index != 1:
				reason = "in one lane an edge joins neighbouring nodes only"
			case seen[[2]int{b, a}]:
				reason = "the same two nodes are already joined the other way"
			}
			if reason != "" {
				problems = append(problems, storyboard.Problem{Path: path(si, fmt.Sprintf("edges[%d]", j)), Message: fmt.Sprintf("the edge %s>%s cannot be drawn: %s", e.From, e.To, reason)})
				continue
			}
			if seen[[2]int{a, b}] {
				continue
			}
			seen[[2]int{a, b}] = true
			r := route{from: a, to: b, upper: a, lower: b, level: f.nodes[a].lane == f.nodes[b].lane}
			if f.nodes[a].lane > f.nodes[b].lane {
				r.upper, r.lower = b, a
			}
			r.gap = f.nodes[r.upper].lane
			f.routes = append(f.routes, r)
		}
	}
	return problems
}

type terminal struct {
	route int
	other float64
}

type nodeSide struct {
	node  int
	below bool
}

func (f *flowLayout) terminals(members []int) (tops, bottoms map[int]int) {
	tops, bottoms = map[int]int{}, map[int]int{}
	for _, r := range f.routes {
		if r.level {
			continue
		}
		if slices.Contains(members, r.lower) {
			tops[r.lower]++
		}
		if slices.Contains(members, r.upper) {
			bottoms[r.upper]++
		}
	}
	return tops, bottoms
}

func (f *flowLayout) padGroups() {
	for g := range f.groups {
		pg := &f.groups[g]
		pg.padTop, pg.padBot = groupPad, groupPad
		for _, r := range f.routes {
			if !slices.Contains(pg.members, r.to) {
				continue
			}
			if r.level {
				if slices.Contains(pg.members, r.from) {
					continue
				}
				if f.nodes[r.from].index < f.nodes[r.to].index {
					pg.lo = min(pg.lo, f.nodes[r.to].box.Min.X-arrowPad)
				} else {
					pg.hi = max(pg.hi, f.nodes[r.to].box.Max.X+arrowPad)
				}
				continue
			}
			if r.to == r.lower {
				pg.padTop = arrowPad
			} else {
				pg.padBot = arrowPad
			}
		}
	}
}

func (f *flowLayout) labelSides(sc storyboard.Scene) map[nodeSide]bool {
	pushed := map[nodeSide]bool{}
	for g := range f.groups {
		pg := &f.groups[g]
		if sc.Groups[pg.source].Label == "" {
			continue
		}
		tops, bottoms := f.terminals(pg.members)
		first := slices.MinFunc(pg.members, func(a, b int) int { return cmp.Compare(f.nodes[a].index, f.nodes[b].index) })
		switch {
		case len(tops) == 0:
		case len(bottoms) == 0:
			pg.below = true
		default:
			pg.below = bottoms[first] < tops[first]
			pg.squeezed = true
			pushed[nodeSide{node: first, below: pg.below}] = true
		}
	}
	return pushed
}

func (f *flowLayout) attach(pushed map[nodeSide]bool) {
	bottoms := make([][]terminal, len(f.nodes))
	tops := make([][]terminal, len(f.nodes))
	for i, r := range f.routes {
		if r.level {
			continue
		}
		bottoms[r.upper] = append(bottoms[r.upper], terminal{route: i, other: f.centreX(r.lower)})
		tops[r.lower] = append(tops[r.lower], terminal{route: i, other: f.centreX(r.upper)})
	}
	byOther := func(a, b terminal) int { return cmp.Compare(a.other, b.other) }
	for n := range f.nodes {
		slices.SortFunc(bottoms[n], byOther)
		for j, line := range f.lines(n, len(bottoms[n]), pushed[nodeSide{node: n, below: true}]) {
			f.routes[bottoms[n][j].route].upLine = line
		}
		slices.SortFunc(tops[n], byOther)
		for j, line := range f.lines(n, len(tops[n]), pushed[nodeSide{node: n, below: false}]) {
			f.routes[tops[n][j].route].lowLine = line
		}
	}
	for range 2 {
		for n := range f.nodes {
			if !pushed[nodeSide{node: n, below: true}] {
				f.align(n, bottoms[n], true)
			}
			if !pushed[nodeSide{node: n, below: false}] {
				f.align(n, tops[n], false)
			}
		}
	}
	for i := range f.routes {
		r := &f.routes[i]
		if r.level {
			continue
		}
		if r.upLine == r.lowLine {
			r.ux = float64(r.upLine) * column
			r.lx = r.ux
			continue
		}
		r.horizontal = true
		r.ux = float64(r.upLine)*column - columnShift
		r.lx = float64(r.lowLine)*column + columnShift
	}
}

func (f flowLayout) span(n, k int) (lo, hi, centred int) {
	b := f.nodes[n].box
	lo = int(math.Ceil((b.Min.X + columnInset) / column))
	hi = int(math.Floor((b.Max.X-columnInset)/column)) - k + 1
	centred = max(lo, min(int(math.Round(f.centreX(n)/column-float64(k-1)/2)), hi))
	return lo, hi, centred
}

func (f *flowLayout) align(n int, ts []terminal, upper bool) {
	if len(ts) == 0 {
		return
	}
	lo, hi, centred := f.span(n, len(ts))
	best, score := centred, -1
	for s := lo; s <= hi; s++ {
		matched := 0
		for j, t := range ts {
			partner := f.routes[t.route].lowLine
			if !upper {
				partner = f.routes[t.route].upLine
			}
			if partner == s+j {
				matched++
			}
		}
		d, bd := s-centred, best-centred
		if matched > score || (matched == score && d*d < bd*bd) {
			best, score = s, matched
		}
	}
	for j, t := range ts {
		if upper {
			f.routes[t.route].upLine = best + j
		} else {
			f.routes[t.route].lowLine = best + j
		}
	}
}

func (f flowLayout) lines(n, k int, right bool) []int {
	if k == 0 {
		return nil
	}
	_, hi, start := f.span(n, k)
	if right {
		start = hi
	}
	out := make([]int, k)
	for j := range out {
		out[j] = start + j
	}
	return out
}

func within(x float64, r route) bool {
	return x > min(r.ux, r.lx) && x < max(r.ux, r.lx)
}

func aboveCost(e, g route) int {
	n := 0
	if within(e.lx, g) {
		n++
	}
	if within(g.ux, e) {
		n++
	}
	return n
}

func (f *flowLayout) order(lanes int) []int {
	levels := make([]int, lanes)
	for gap := 0; gap+1 < lanes; gap++ {
		var rs []int
		for i, r := range f.routes {
			if r.horizontal && r.gap == gap {
				rs = append(rs, i)
			}
		}
		n := len(rs)
		first := make([][]bool, n)
		for a := range first {
			first[a] = make([]bool, n)
		}
		for a := 0; a < n; a++ {
			for b := a + 1; b < n; b++ {
				ab, ba := aboveCost(f.routes[rs[a]], f.routes[rs[b]]), aboveCost(f.routes[rs[b]], f.routes[rs[a]])
				switch {
				case ab < ba:
					first[a][b] = true
				case ba < ab:
					first[b][a] = true
				}
			}
		}
		f.stack(rs, first)
		for _, i := range rs {
			levels[gap] = max(levels[gap], f.routes[i].track+1)
		}
	}
	return levels
}

func (f *flowLayout) stack(rs []int, first [][]bool) {
	n := len(rs)
	done := make([]bool, n)
	left := func(a int) float64 { return min(f.routes[rs[a]].ux, f.routes[rs[a]].lx) }
	meets := func(a, b int) bool {
		r, o := f.routes[rs[a]], f.routes[rs[b]]
		return max(min(r.ux, r.lx), min(o.ux, o.lx)) < min(max(r.ux, r.lx), max(o.ux, o.lx))+runClearance
	}
	for level, placed := 0, 0; placed < n; level++ {
		var ready []int
		pick, least := -1, n+1
		for a := 0; a < n; a++ {
			if done[a] {
				continue
			}
			waiting := 0
			for b := 0; b < n; b++ {
				if !done[b] && first[b][a] {
					waiting++
				}
			}
			if waiting == 0 {
				ready = append(ready, a)
			}
			if waiting < least {
				pick, least = a, waiting
			}
		}
		if len(ready) == 0 {
			ready = []int{pick}
		}
		slices.SortStableFunc(ready, func(a, b int) int { return cmp.Compare(left(a), left(b)) })
		var row []int
		for _, a := range ready {
			if slices.ContainsFunc(row, func(b int) bool { return meets(a, b) }) {
				continue
			}
			row = append(row, a)
			f.routes[rs[a]].track = level
		}
		for _, a := range row {
			done[a] = true
		}
		placed += len(row)
	}
}

func (f flowLayout) path(r route, trackY float64) []picture.Point {
	if r.level {
		a, b := f.nodes[r.from].box, f.nodes[r.to].box
		y := math.Floor((a.Min.Y + a.Max.Y) / 2)
		if f.nodes[r.from].index < f.nodes[r.to].index {
			return []picture.Point{{X: a.Max.X, Y: y}, {X: b.Min.X - arrowShort, Y: y}}
		}
		return []picture.Point{{X: a.Min.X, Y: y}, {X: b.Max.X + arrowShort, Y: y}}
	}
	up, low := f.nodes[r.upper].box, f.nodes[r.lower].box
	pts := []picture.Point{{X: r.ux, Y: up.Max.Y}, {X: r.ux, Y: trackY}, {X: r.lx, Y: trackY}, {X: r.lx, Y: low.Min.Y}}
	if !r.horizontal {
		pts = []picture.Point{pts[0], pts[3]}
	}
	if r.from == r.lower {
		slices.Reverse(pts)
		pts[len(pts)-1].Y += arrowShort
	} else {
		pts[len(pts)-1].Y -= arrowShort
	}
	return pts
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
		pg := placedGroup{source: j, members: members, lane: f.nodes[members[0]].lane, lo: math.Inf(1), hi: math.Inf(-1)}
		for _, n := range members {
			pg.lo = min(pg.lo, f.nodes[n].box.Min.X-groupPad)
			pg.hi = max(pg.hi, f.nodes[n].box.Max.X+groupPad)
		}
		f.groups = append(f.groups, pg)
	}
}

type span struct {
	lo, hi float64
}

func freeSpans(lo, hi float64, columns []float64) []span {
	slices.Sort(columns)
	var out []span
	at := lo
	for _, c := range columns {
		if c-labelClearance > at {
			out = append(out, span{lo: at, hi: c - labelClearance})
		}
		at = max(at, c+labelClearance)
	}
	if hi > at {
		out = append(out, span{lo: at, hi: hi})
	}
	return out
}

type labelSide struct {
	below   bool
	columns []float64
}

func (f *flowLayout) fitGroupLabels(sc storyboard.Scene, si int, m picture.Measurer) []storyboard.Problem {
	var problems []storyboard.Problem
	for g := range f.groups {
		pg := &f.groups[g]
		label := sc.Groups[pg.source].Label
		if label == "" {
			continue
		}
		p := path(si, fmt.Sprintf("groups[%d].label", pg.source))
		if _, err := fit(m, picture.SansMedium, groupLabelSize, pg.hi-pg.lo, 2, label); err != nil {
			msg := fmt.Sprintf("the group label %q needs more than two lines above its group; shorten it", label)
			if err.word != "" {
				msg = fmt.Sprintf("the word %q in the group label %q is wider than its group; shorten that word or break it with a space", err.word, label)
			}
			problems = append(problems, storyboard.Problem{Path: p, Message: msg})
			continue
		}
		var tops, bottoms []float64
		for _, r := range f.routes {
			if r.level {
				continue
			}
			if slices.Contains(pg.members, r.lower) {
				tops = append(tops, r.lx)
			}
			if slices.Contains(pg.members, r.upper) {
				bottoms = append(bottoms, r.ux)
			}
		}
		sides := []labelSide{{below: false, columns: tops}, {below: true, columns: bottoms}}
		if pg.below {
			sides[0], sides[1] = sides[1], sides[0]
		}
		if !pg.squeezed {
			sides = sides[:1]
		}
		if !f.fitGroupLabel(pg, m, label, sides) {
			problems = append(problems, storyboard.Problem{Path: p, Message: fmt.Sprintf("the group label %q has no room between the arrows that enter its group from above and leave it below; shorten it", label)})
		}
	}
	return problems
}

func (f *flowLayout) fitGroupLabel(pg *placedGroup, m picture.Measurer, label string, sides []labelSide) bool {
	most := 2
	if pg.squeezed {
		most = 3
	}
	for lines := 2; lines <= most; lines++ {
		for _, side := range sides {
			for _, s := range freeSpans(pg.lo, pg.hi, side.columns) {
				x := math.Ceil(s.lo)
				if ls, err := fit(m, picture.SansMedium, groupLabelSize, math.Floor(s.hi)-x, lines, label); err == nil {
					pg.below, pg.x, pg.lines = side.below, x, ls
					pg.w = math.Ceil(widest(m, picture.SansMedium, groupLabelSize, ls))
					return true
				}
			}
		}
	}
	return false
}

func (f *flowLayout) placeGroups() {
	for g := range f.groups {
		pg := &f.groups[g]
		top, bottom := math.Inf(1), math.Inf(-1)
		for _, n := range pg.members {
			top = min(top, f.nodes[n].box.Min.Y)
			bottom = max(bottom, f.nodes[n].box.Max.Y)
		}
		pg.box = picture.Rect{
			Min:         picture.Point{X: pg.lo, Y: top - pg.padTop},
			Max:         picture.Point{X: pg.hi, Y: bottom + pg.padBot},
			Radius:      groupRadius,
			StrokeWidth: groupStroke,
			Dash:        []float64{8, 6},
		}
		if len(pg.lines) == 0 {
			continue
		}
		y := pg.box.Min.Y - groupLabelGap - float64(len(pg.lines))*groupLabelLH
		if pg.below {
			y = pg.box.Max.Y + groupLabelGap
		}
		pg.label = &picture.Text{TopLeft: picture.Point{X: pg.x, Y: y}, Width: pg.w, Lines: pg.lines, Font: picture.SansMedium, Size: groupLabelSize, LineHeight: groupLabelLH, Align: picture.Start}
	}
}
