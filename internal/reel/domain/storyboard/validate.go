package storyboard

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxQuoted    = 40
	maxFlowEdges = (MaxNodesPerLane-1)*MaxLanes + (MaxLanes-1)*MaxNodesPerLane*MaxNodesPerLane
	maxChainIDs  = maxFlowEdges + 1
	maxFocus     = MaxLanes*MaxNodesPerLane + maxFlowEdges
)

type nodeRef struct {
	id   string
	lane int
	pos  int
	path string
}

type validator struct {
	problems []Problem
}

func (s Storyboard) Validate() error {
	v := &validator{}
	v.storyboard(s)
	if len(v.problems) == 0 {
		return nil
	}
	return &Invalid{Problems: v.problems}
}

func (v *validator) add(path string, format string, args ...any) {
	v.problems = append(v.problems, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

func quote(s string) string {
	if utf8.RuneCountInString(s) > maxQuoted {
		s = string([]rune(s)[:maxQuoted]) + "…"
	}
	return strconv.Quote(s)
}

func blank(s string) bool {
	return strings.TrimSpace(s) == ""
}

func (v *validator) length(path string, what string, value string, limit int) {
	if n := utf8.RuneCountInString(value); n > limit {
		v.add(path, "the %s %s is %d characters; the limit is %d", what, quote(value), n, limit)
	}
}

func (v *validator) storyboard(s Storyboard) {
	if blank(s.Video) {
		v.add("video", "the video needs a title")
	} else {
		v.length("video", "video title", s.Video, MaxVideo)
	}
	if s.Theme != Ink && s.Theme != Paper {
		v.add("theme", "the theme is %s; use \"ink\" or \"paper\"", quote(string(s.Theme)))
	}
	if len(s.Scenes) < 1 || len(s.Scenes) > MaxScenes {
		v.add("scenes", "a storyboard needs 1 to %d scenes; this one has %d", MaxScenes, len(s.Scenes))
	}
	if len(s.Scenes) > MaxScenes {
		return
	}
	for i, scene := range s.Scenes {
		v.scene(fmt.Sprintf("scenes[%d]", i), scene)
	}
}

func article(k Kind) string {
	if k == Outro {
		return "an"
	}
	return "a"
}

func (v *validator) scene(base string, sc Scene) {
	switch sc.Kind {
	case Title, Flow, Points, Outro:
	default:
		v.add(base, "the scene has no known kind; use title, flow, points or outro")
		return
	}
	kind := sc.Kind.String()
	headingPath := base + "." + kind
	if blank(sc.Heading) {
		v.add(headingPath, "the %s scene needs a heading", kind)
	} else {
		v.length(headingPath, "heading", sc.Heading, MaxHeading)
	}

	hasNote := sc.Kind == Title || sc.Kind == Outro
	if hasNote {
		v.length(base+".note", "note", sc.Note, MaxNote)
	} else if sc.Note != "" {
		v.extra(base+".note", sc.Kind, "note")
	}
	if sc.Kind != Flow {
		if len(sc.Lanes) > 0 {
			v.extra(base+".lanes", sc.Kind, "lanes")
		}
		if len(sc.Groups) > 0 {
			v.extra(base+".groups", sc.Kind, "groups")
		}
		if len(sc.Edges) > 0 {
			v.extra(base+".edges", sc.Kind, "edges")
		}
		if len(sc.Steps) > 0 {
			v.extra(base+".steps", sc.Kind, "steps")
		}
	}
	if sc.Kind != Points && len(sc.Items) > 0 {
		v.extra(base+".items", sc.Kind, "items")
	}

	switch sc.Kind {
	case Points:
		v.points(base, sc)
	case Flow:
		v.flow(base, sc)
	}
}

func (v *validator) extra(path string, k Kind, field string) {
	v.add(path, "%s %s scene has no %s", article(k), k.String(), field)
}

func (v *validator) points(base string, sc Scene) {
	if len(sc.Items) < 1 || len(sc.Items) > MaxItems {
		v.add(base+".items", "a points scene needs 1 to %d items; this one has %d", MaxItems, len(sc.Items))
	}
	if len(sc.Items) > MaxItems {
		return
	}
	for i, item := range sc.Items {
		path := fmt.Sprintf("%s.items[%d]", base, i)
		if blank(item) {
			v.add(path, "item %d is blank", i+1)
		} else {
			v.length(path, "item", item, MaxItem)
		}
	}
}

func validID(id string) bool {
	if id == "" || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	for i := 1; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

type flowIndex struct {
	byID  map[string]nodeRef
	order []nodeRef
	names []string
}

func (v *validator) flow(base string, sc Scene) {
	if len(sc.Lanes) < 1 || len(sc.Lanes) > MaxLanes {
		v.add(base+".lanes", "a flow needs 1 to %d lanes; this one has %d", MaxLanes, len(sc.Lanes))
	}
	if len(sc.Lanes) > MaxLanes {
		return
	}
	idx, fits := v.lanes(base, sc)
	if !fits {
		return
	}
	declared, fits := v.edges(base, sc, idx)
	if !fits {
		return
	}
	v.groups(base, sc, idx)
	v.steps(base, sc, idx, declared)
}

func (v *validator) lanes(base string, sc Scene) (*flowIndex, bool) {
	idx := &flowIndex{byID: map[string]nodeRef{}}
	for _, lane := range sc.Lanes {
		if len(lane.Nodes) > MaxNodesPerLane {
			for li := range sc.Lanes {
				if len(sc.Lanes[li].Nodes) > MaxNodesPerLane {
					v.add(fmt.Sprintf("%s.lanes[%d]", base, li), "lane %d needs 1 to %d nodes; it has %d", li+1, MaxNodesPerLane, len(sc.Lanes[li].Nodes))
				}
			}
			return idx, false
		}
	}
	for li, lane := range sc.Lanes {
		lanePath := fmt.Sprintf("%s.lanes[%d]", base, li)
		if len(lane.Nodes) < 1 || len(lane.Nodes) > MaxNodesPerLane {
			v.add(lanePath, "lane %d needs 1 to %d nodes; it has %d", li+1, MaxNodesPerLane, len(lane.Nodes))
		}
		for ni, nd := range lane.Nodes {
			indexPath := fmt.Sprintf("%s[%d]", lanePath, ni)
			path := indexPath
			named := false
			switch _, taken := idx.byID[nd.ID]; {
			case !validID(nd.ID):
				v.add(indexPath, "the node id %s is not usable; start with a lowercase letter and use only lowercase letters, digits, \"-\" and \"_\"", quote(nd.ID))
			case taken:
				v.add(indexPath, "the node id %s is used twice in this flow", quote(nd.ID))
			default:
				named = true
				path = lanePath + "." + nd.ID
				ref := nodeRef{id: nd.ID, lane: li, pos: ni, path: path}
				idx.byID[nd.ID] = ref
				idx.order = append(idx.order, ref)
				idx.names = append(idx.names, nd.ID)
			}
			if blank(nd.Label) {
				if named {
					v.add(path, "the node %s needs a label", quote(nd.ID))
				} else {
					v.add(path, "node %d in lane %d needs a label", ni+1, li+1)
				}
			} else {
				v.length(path, "node label", nd.Label, MaxLabel)
			}
		}
	}
	return idx, true
}

func (v *validator) ids(path string, c Chain, idx *flowIndex) bool {
	ok := true
	if slices.Contains(c, "") {
		v.add(path, "the chain %s has an empty id", quote(strings.Join(c, ">")))
		ok = false
	}
	for _, id := range c {
		if id == "" {
			continue
		}
		if _, known := idx.byID[id]; known {
			continue
		}
		v.unknown(path, id, idx)
		ok = false
	}
	return ok
}

func (v *validator) unknown(path string, id string, idx *flowIndex) {
	if guess, ok := Suggest(id, idx.names); ok {
		v.add(path, "no node is called %s (did you mean %s?)", quote(id), quote(guess))
		return
	}
	v.add(path, "no node is called %s", quote(id))
}

func (v *validator) edges(base string, sc Scene, idx *flowIndex) (map[Edge]bool, bool) {
	declared := map[Edge]bool{}
	if len(sc.Edges) > maxFlowEdges {
		v.add(base+".edges", "a flow of %d lanes of %d nodes has at most %d edges; this one has %d", MaxLanes, MaxNodesPerLane, maxFlowEdges, len(sc.Edges))
		return declared, false
	}
	for ci, chain := range sc.Edges {
		path := fmt.Sprintf("%s.edges[%d]", base, ci)
		if len(chain) > maxChainIDs {
			v.add(path, "an edge chain joins at most %d nodes; this one has %d", maxChainIDs, len(chain))
			continue
		}
		if len(chain) < 2 {
			v.add(path, "the edge %s needs at least two nodes joined by \">\", as in \"a>b\"", quote(strings.Join(chain, ">")))
		}
		v.ids(path, chain, idx)
		for _, e := range chain.Edges() {
			from, fromOK := idx.byID[e.From]
			to, toOK := idx.byID[e.To]
			if !fromOK || !toOK {
				continue
			}
			text := quote(e.From + ">" + e.To)
			switch {
			case e.From == e.To:
				v.add(path, "the edge %s joins a node to itself", text)
				continue
			case declared[e]:
				v.add(path, "the edge %s is declared twice", text)
			case declared[Edge{From: e.To, To: e.From}]:
				v.add(path, "the edge %s runs against %s; only one direction can be drawn between two nodes", text, quote(e.To+">"+e.From))
			case from.lane == to.lane && abs(from.pos-to.pos) != 1:
				v.add(path, "the edge %s skips a node; an edge joins neighbouring nodes in a lane", text)
			case from.lane != to.lane && abs(from.lane-to.lane) != 1:
				v.add(path, "the edge %s skips a lane; an edge joins nodes in adjacent lanes", text)
			}
			declared[e] = true
		}
	}
	return declared, true
}

func (v *validator) groups(base string, sc Scene, idx *flowIndex) {
	if len(sc.Groups) > MaxGroups {
		v.add(base+".groups", "a flow allows at most %d groups; this one has %d", MaxGroups, len(sc.Groups))
	}
	if len(sc.Groups) > MaxGroups {
		return
	}
	owner := map[string]string{}
	for gi, g := range sc.Groups {
		path := fmt.Sprintf("%s.groups[%d]", base, gi)
		if blank(g.Label) {
			v.add(path+".label", "the group needs a label")
		} else {
			v.length(path+".label", "group label", g.Label, MaxGroupLabel)
		}
		if len(g.Nodes) == 0 {
			v.add(path, "the group %s needs at least one node", quote(g.Label))
			continue
		}
		if len(g.Nodes) > MaxNodesPerLane {
			v.add(path, "the group %s has %d nodes; a lane holds at most %d", quote(g.Label), len(g.Nodes), MaxNodesPerLane)
			continue
		}
		clean := true
		seen := map[string]bool{}
		var members []nodeRef
		for ni, id := range g.Nodes {
			nodePath := fmt.Sprintf("%s.nodes[%d]", path, ni)
			ref, known := idx.byID[id]
			switch {
			case !known:
				v.unknown(nodePath, id, idx)
				clean = false
			case seen[id]:
				v.add(nodePath, "the node %s is listed twice in this group", quote(id))
				clean = false
			case owner[id] != "":
				v.add(nodePath, "the node %s is already in the group %s", quote(id), quote(owner[id]))
				clean = false
			default:
				seen[id] = true
				owner[id] = g.Label
				members = append(members, ref)
			}
		}
		if !clean {
			continue
		}
		lo, hi := members[0].pos, members[0].pos
		sameLane := true
		for _, m := range members {
			sameLane = sameLane && m.lane == members[0].lane
			lo, hi = min(lo, m.pos), max(hi, m.pos)
		}
		switch {
		case !sameLane:
			v.add(path, "the group %s has nodes in more than one lane", quote(g.Label))
		case hi-lo+1 != len(members):
			v.add(path, "the group %s skips a node; its nodes must be next to each other", quote(g.Label))
		}
	}
}

func (v *validator) steps(base string, sc Scene, idx *flowIndex, declared map[Edge]bool) {
	if len(sc.Steps) < 1 || len(sc.Steps) > MaxSteps {
		v.add(base+".steps", "a flow needs 1 to %d steps; this one has %d", MaxSteps, len(sc.Steps))
	}
	if len(sc.Steps) > MaxSteps {
		return
	}
	focused := map[string]bool{}
	for si, st := range sc.Steps {
		path := fmt.Sprintf("%s.steps[%d]", base, si)
		if blank(st.Say) {
			v.add(path+".say", "step %d needs a caption (say)", si+1)
		} else {
			v.length(path+".say", "caption", st.Say, MaxCaption)
		}
		if len(st.Focus) == 0 {
			v.add(path+".focus", "step %d needs something to focus", si+1)
		}
		if len(st.Focus) > maxFocus {
			v.add(path+".focus", "step %d focuses %d chains; the limit is %d", si+1, len(st.Focus), maxFocus)
			continue
		}
		for fi, chain := range st.Focus {
			focusPath := fmt.Sprintf("%s.focus[%d]", path, fi)
			if len(chain) == 0 {
				v.add(focusPath, "the focus chain is empty; name at least one node")
				continue
			}
			if len(chain) > maxChainIDs {
				v.add(focusPath, "a focus chain joins at most %d nodes; this one has %d", maxChainIDs, len(chain))
				continue
			}
			for _, id := range chain {
				focused[id] = true
			}
			v.ids(focusPath, chain, idx)
			for _, e := range chain.Edges() {
				_, fromOK := idx.byID[e.From]
				_, toOK := idx.byID[e.To]
				if fromOK && toOK && !declared[e] {
					v.add(focusPath, "no edge goes from %s to %s", quote(e.From), quote(e.To))
				}
			}
		}
		switch {
		case st.Hold < 0:
			v.add(path+".hold", "the hold is %s; it cannot be negative", st.Hold)
		case st.Hold > MaxHold:
			v.add(path+".hold", "the hold is %s; the limit is %s", st.Hold, MaxHold)
		}
	}
	if len(sc.Steps) == 0 {
		return
	}
	for _, ref := range idx.order {
		if !focused[ref.id] {
			v.add(ref.path, "the node %s is never focused by a step, so it would never appear", quote(ref.id))
		}
	}
}
