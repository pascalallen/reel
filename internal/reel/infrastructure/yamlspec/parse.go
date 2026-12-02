package yamlspec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const (
	maxProblems = 100
	maxQuoted   = 40
	maxSyntax   = 200
)

var (
	syntaxLine   = regexp.MustCompile(`line (\d+)`)
	syntaxPrefix = regexp.MustCompile(`^line \d+: `)
)

var (
	sceneKinds = map[string]storyboard.Kind{
		"title":  storyboard.Title,
		"flow":   storyboard.Flow,
		"points": storyboard.Points,
		"outro":  storyboard.Outro,
	}
	kindKeys   = []string{"title", "flow", "points", "outro"}
	sceneKeys  = []string{"title", "flow", "points", "outro", "note", "lanes", "groups", "edges", "steps", "items"}
	keysByKind = map[storyboard.Kind][]string{
		storyboard.Title:  {"title", "note"},
		storyboard.Flow:   {"flow", "lanes", "groups", "edges", "steps"},
		storyboard.Points: {"points", "items"},
		storyboard.Outro:  {"outro", "note"},
	}
)

type location struct {
	line   int
	column int
}

type decoder struct {
	positions map[string]location
	problems  []storyboard.Problem
}

func quote(s string) string {
	if utf8.RuneCountInString(s) > maxQuoted {
		s = string([]rune(s)[:maxQuoted]) + "…"
	}
	return strconv.Quote(s)
}

func place(n *yaml.Node) location {
	if n == nil || n.Line < 1 {
		return location{1, 1}
	}
	return location{n.Line, max(n.Column, 1)}
}

func parse(data []byte) (storyboard.Storyboard, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return storyboard.Storyboard{}, emptyFile()
		}
		return storyboard.Storyboard{}, finish([]storyboard.Problem{syntaxProblem(err, data)})
	}
	var next yaml.Node
	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		at := place(&next)
		if err != nil {
			at = syntaxProblemPlace(err)
		}
		return storyboard.Storyboard{}, single(`a storyboard is one YAML document; remove everything after the first "---"`, at.line, at.column)
	}
	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		return storyboard.Storyboard{}, emptyFile()
	}
	root := doc.Content[0]

	d := &decoder{positions: map[string]location{}}
	d.rejectAnchors(root)
	if len(d.problems) > 0 {
		return storyboard.Storyboard{}, finish(d.problems)
	}
	sb := d.storyboard(root)
	if len(d.problems) > 0 {
		return storyboard.Storyboard{}, finish(d.problems)
	}
	err := sb.Validate()
	if err == nil {
		return sb, nil
	}
	var invalid *storyboard.Invalid
	if !errors.As(err, &invalid) {
		return storyboard.Storyboard{}, err
	}
	rootAt := place(root)
	problems := make([]storyboard.Problem, 0, len(invalid.Problems))
	for _, p := range invalid.Problems {
		at := d.locate(p.Path, rootAt)
		p.Line, p.Column = at.line, at.column
		problems = append(problems, p)
	}
	return storyboard.Storyboard{}, finish(problems)
}

func emptyFile() error {
	return single("the file is empty; a storyboard needs video and scenes", 1, 1)
}

func finish(problems []storyboard.Problem) error {
	sort.SliceStable(problems, func(i, j int) bool {
		if problems[i].Line != problems[j].Line {
			return problems[i].Line < problems[j].Line
		}
		return problems[i].Column < problems[j].Column
	})
	if len(problems) > maxProblems {
		last := problems[maxProblems-1]
		more := len(problems) - maxProblems
		problems = append(problems[:maxProblems:maxProblems], storyboard.Problem{
			Message: fmt.Sprintf("%d more problems are not shown", more),
			Line:    last.Line,
			Column:  last.Column,
		})
	}
	return &storyboard.Invalid{Problems: problems}
}

func syntaxProblemPlace(err error) location {
	if m := syntaxLine.FindStringSubmatch(err.Error()); m != nil {
		if n, convErr := strconv.Atoi(m[1]); convErr == nil && n > 0 {
			return location{n, 1}
		}
	}
	return location{1, 1}
}

func syntaxProblem(err error, data []byte) storyboard.Problem {
	at := syntaxProblemPlace(err)
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	msg = syntaxPrefix.ReplaceAllString(msg, "")
	if utf8.RuneCountInString(msg) > maxSyntax {
		msg = string([]rune(msg)[:maxSyntax]) + "…"
	}
	msg = "the YAML cannot be read: " + msg
	if indentedWithTab(data, at.line) {
		msg += "; indent with spaces, YAML does not allow tabs"
	}
	return storyboard.Problem{Message: msg, Line: at.line, Column: at.column}
}

func indentedWithTab(data []byte, line int) bool {
	lines := bytes.SplitN(data, []byte("\n"), line+1)
	if line > len(lines) {
		return false
	}
	text := lines[line-1]
	trimmed := bytes.TrimLeft(text, " ")
	return len(trimmed) > 0 && trimmed[0] == '\t'
}

func (d *decoder) rejectAnchors(root *yaml.Node) {
	stack := []*yaml.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch {
		case n.Kind == yaml.AliasNode:
			d.report("", n, "anchors and aliases are not allowed; write the value out")
			continue
		case n.Anchor != "":
			d.report("", n, "anchors and aliases are not allowed; write the value out")
		}
		stack = append(stack, n.Content...)
	}
}

func (d *decoder) report(path string, n *yaml.Node, format string, args ...any) {
	at := place(n)
	d.problems = append(d.problems, storyboard.Problem{Path: path, Message: fmt.Sprintf(format, args...), Line: at.line, Column: at.column})
}

func (d *decoder) mark(path string, n *yaml.Node) {
	if _, taken := d.positions[path]; !taken {
		d.positions[path] = place(n)
	}
}

func (d *decoder) locate(path string, root location) location {
	for {
		if at, ok := d.positions[path]; ok {
			return at
		}
		if path == "" {
			return root
		}
		path = parent(path)
	}
}

func parent(path string) string {
	if strings.HasSuffix(path, "]") {
		return path[:strings.LastIndex(path, "[")]
	}
	i := strings.LastIndex(path, ".")
	if i < 0 {
		return ""
	}
	return path[:i]
}

func join(path string, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func describe(n *yaml.Node) string {
	switch {
	case isNull(n):
		return "empty"
	case n.Kind == yaml.ScalarNode:
		return "text"
	case n.Kind == yaml.SequenceNode:
		return "a list"
	case n.Kind == yaml.MappingNode:
		return "a mapping"
	case n.Kind == yaml.AliasNode:
		return "an alias"
	}
	return "something else"
}

func (d *decoder) wrongType(path string, n *yaml.Node, subject string, want string) {
	d.report(path, n, "%s should be %s, but it is %s", subject, want, describe(n))
}

func (d *decoder) text(path string, subject string, n *yaml.Node) string {
	d.mark(path, n)
	if isNull(n) {
		return ""
	}
	if n.Kind != yaml.ScalarNode {
		d.wrongType(path, n, subject, "text")
		return ""
	}
	return n.Value
}

func (d *decoder) list(path string, subject string, n *yaml.Node) []*yaml.Node {
	d.mark(path, n)
	if isNull(n) {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		d.wrongType(path, n, subject, "a list")
		return nil
	}
	return n.Content
}

func (d *decoder) fields(n *yaml.Node, path string, allowed []string) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			d.wrongType(path, key, "a key", "text")
			continue
		}
		name := key.Value
		switch _, seen := out[name]; {
		case !slices.Contains(allowed, name):
			if guess, ok := storyboard.Suggest(name, allowed); ok {
				d.report(join(path, name), key, "unknown key %s (did you mean %s?)", quote(name), quote(guess))
			} else {
				d.report(join(path, name), key, "unknown key %s", quote(name))
			}
		case seen:
			d.report(join(path, name), key, "%s is written twice", quote(name))
		default:
			out[name] = value
		}
	}
	return out
}

func (d *decoder) storyboard(root *yaml.Node) storyboard.Storyboard {
	var sb storyboard.Storyboard
	if root.Kind != yaml.MappingNode {
		d.wrongType("", root, "the storyboard", "a mapping with video, theme and scenes")
		return sb
	}
	f := d.fields(root, "", []string{"video", "theme", "scenes"})
	if v, ok := f["video"]; ok {
		sb.Video = d.text("video", `"video"`, v)
	}
	sb.Theme = storyboard.Ink
	if v, ok := f["theme"]; ok {
		sb.Theme = storyboard.Theme(d.text("theme", `"theme"`, v))
	}
	if v, ok := f["scenes"]; ok {
		for i, n := range d.list("scenes", `"scenes"`, v) {
			sb.Scenes = append(sb.Scenes, d.scene(fmt.Sprintf("scenes[%d]", i), n))
		}
	}
	return sb
}

func joinNames(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (d *decoder) scene(path string, n *yaml.Node) storyboard.Scene {
	d.mark(path, n)
	var sc storyboard.Scene
	if n.Kind != yaml.MappingNode {
		d.wrongType(path, n, "a scene", "a mapping")
		return sc
	}
	var present []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		if key.Kind == yaml.ScalarNode && slices.Contains(kindKeys, key.Value) && !slices.Contains(present, key.Value) {
			present = append(present, key.Value)
		}
	}
	allowed := sceneKeys
	kindKey := ""
	if len(present) == 1 {
		kindKey = present[0]
		sc.Kind = sceneKinds[kindKey]
		allowed = keysByKind[sc.Kind]
	} else {
		has := "none"
		if len(present) > 1 {
			has = joinNames(present)
		}
		d.report(path, n, "a scene needs exactly one of title, flow, points or outro; this one has %s", has)
	}
	f := d.fields(n, path, allowed)
	if kindKey != "" {
		sc.Heading = d.text(path+"."+kindKey, `"`+kindKey+`"`, f[kindKey])
	}
	if v, ok := f["note"]; ok {
		sc.Note = d.text(path+".note", `"note"`, v)
	}
	if v, ok := f["lanes"]; ok {
		sc.Lanes = d.lanes(path+".lanes", v)
	}
	if v, ok := f["groups"]; ok {
		sc.Groups = d.groups(path+".groups", v)
	}
	if v, ok := f["edges"]; ok {
		for i, e := range d.list(path+".edges", `"edges"`, v) {
			p := fmt.Sprintf("%s.edges[%d]", path, i)
			sc.Edges = append(sc.Edges, parseChain(d.text(p, "an edge", e)))
		}
	}
	if v, ok := f["steps"]; ok {
		sc.Steps = d.steps(path+".steps", v)
	}
	if v, ok := f["items"]; ok {
		for i, e := range d.list(path+".items", `"items"`, v) {
			sc.Items = append(sc.Items, d.text(fmt.Sprintf("%s.items[%d]", path, i), "an item", e))
		}
	}
	return sc
}

func parseChain(s string) storyboard.Chain {
	parts := strings.Split(s, ">")
	chain := make(storyboard.Chain, len(parts))
	for i, part := range parts {
		chain[i] = strings.TrimSpace(part)
	}
	return chain
}

func (d *decoder) lanes(path string, n *yaml.Node) []storyboard.Lane {
	var lanes []storyboard.Lane
	for li, laneNode := range d.list(path, `"lanes"`, n) {
		lanePath := fmt.Sprintf("%s[%d]", path, li)
		d.mark(lanePath, laneNode)
		var lane storyboard.Lane
		if laneNode.Kind != yaml.SequenceNode {
			d.wrongType(lanePath, laneNode, "a lane", "a list of nodes written id: Label")
			lanes = append(lanes, lane)
			continue
		}
		for ni, entry := range laneNode.Content {
			indexPath := fmt.Sprintf("%s[%d]", lanePath, ni)
			d.mark(indexPath, entry)
			if entry.Kind != yaml.MappingNode || len(entry.Content) != 2 || entry.Content[0].Kind != yaml.ScalarNode {
				d.report(indexPath, entry, "a node is written id: Label, as in cart: Cart")
				continue
			}
			key, value := entry.Content[0], entry.Content[1]
			idPath := lanePath + "." + key.Value
			d.mark(idPath, key)
			lane.Nodes = append(lane.Nodes, storyboard.Node{ID: key.Value, Label: d.text(idPath, "a node label", value)})
		}
		lanes = append(lanes, lane)
	}
	return lanes
}

func (d *decoder) groups(path string, n *yaml.Node) []storyboard.Group {
	var groups []storyboard.Group
	for gi, entry := range d.list(path, `"groups"`, n) {
		groupPath := fmt.Sprintf("%s[%d]", path, gi)
		d.mark(groupPath, entry)
		var g storyboard.Group
		if entry.Kind != yaml.MappingNode {
			d.wrongType(groupPath, entry, "a group", "a mapping with label and nodes")
			groups = append(groups, g)
			continue
		}
		f := d.fields(entry, groupPath, []string{"label", "nodes"})
		if v, ok := f["label"]; ok {
			g.Label = d.text(groupPath+".label", `"label"`, v)
		}
		if v, ok := f["nodes"]; ok {
			for ni, id := range d.list(groupPath+".nodes", `"nodes"`, v) {
				g.Nodes = append(g.Nodes, d.text(fmt.Sprintf("%s.nodes[%d]", groupPath, ni), "a node id", id))
			}
		}
		groups = append(groups, g)
	}
	return groups
}

func (d *decoder) steps(path string, n *yaml.Node) []storyboard.Step {
	var steps []storyboard.Step
	for si, entry := range d.list(path, `"steps"`, n) {
		stepPath := fmt.Sprintf("%s[%d]", path, si)
		d.mark(stepPath, entry)
		var st storyboard.Step
		if entry.Kind != yaml.MappingNode {
			d.wrongType(stepPath, entry, "a step", "a mapping with focus, say and hold")
			steps = append(steps, st)
			continue
		}
		f := d.fields(entry, stepPath, []string{"focus", "say", "hold"})
		if v, ok := f["focus"]; ok {
			st.Focus = d.focus(stepPath+".focus", v)
		}
		if v, ok := f["say"]; ok {
			st.Say = d.text(stepPath+".say", `"say"`, v)
		}
		if v, ok := f["hold"]; ok {
			st.Hold = d.hold(stepPath+".hold", v)
		}
		steps = append(steps, st)
	}
	return steps
}

func (d *decoder) focus(path string, n *yaml.Node) []storyboard.Chain {
	if n.Kind == yaml.ScalarNode && !isNull(n) {
		d.mark(path, n)
		d.mark(path+"[0]", n)
		return []storyboard.Chain{parseChain(n.Value)}
	}
	var chains []storyboard.Chain
	for i, e := range d.list(path, `"focus"`, n) {
		chains = append(chains, parseChain(d.text(fmt.Sprintf("%s[%d]", path, i), "a focus chain", e)))
	}
	return chains
}

func (d *decoder) hold(path string, n *yaml.Node) time.Duration {
	d.mark(path, n)
	if isNull(n) {
		return 0
	}
	if n.Kind != yaml.ScalarNode {
		d.wrongType(path, n, `"hold"`, "a duration such as 2s")
		return 0
	}
	hold, err := time.ParseDuration(n.Value)
	if err != nil {
		d.report(path, n, "the hold %s is not a duration; write it as 2s or 1500ms", quote(n.Value))
		return 0
	}
	return hold
}
