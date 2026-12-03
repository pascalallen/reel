package yamlspec

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const (
	maxProblems = 100
	maxQuoted   = 40
	maxSyntax   = 200
	maxNesting  = 1000
	maxKeys     = 10000
	byteOrder   = "\ufeff"
	oneDocument = `a storyboard is one YAML document; remove everything after the first "---"`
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

func at(tk *token.Token) location {
	if tk == nil || tk.Position == nil || tk.Position.Line < 1 {
		return location{}
	}
	return location{tk.Position.Line, max(tk.Position.Column, 1)}
}

func place(n ast.Node) location {
	switch n := n.(type) {
	case nil:
		return location{}
	case *ast.MappingNode:
		if !n.IsFlowStyle && len(n.Values) > 0 {
			return place(n.Values[0])
		}
	case *ast.MappingValueNode:
		return place(n.Key)
	}
	return at(n.GetToken())
}

func parse(data []byte) (storyboard.Storyboard, error) {
	src := strings.TrimPrefix(string(data), byteOrder)
	if loc, message, bad := unreadable(src); bad {
		return storyboard.Storyboard{}, problemAt(loc, message)
	}
	tokens := lexer.Tokenize(src)
	if tk := tokens.InvalidToken(); tk == nil {
		if tk := tooDeep(tokens); tk != nil {
			return storyboard.Storyboard{}, problemAt(at(tk), fmt.Sprintf("the YAML nests more than %d levels deep; a storyboard needs only a few", maxNesting))
		}
		if tk := tooManyKeys(tokens); tk != nil {
			return storyboard.Storyboard{}, problemAt(at(tk), fmt.Sprintf("a mapping has more than %d keys; a storyboard needs far fewer", maxKeys))
		}
		if tk := secondDocument(tokens); tk != nil {
			return storyboard.Storyboard{}, problemAt(at(tk), oneDocument)
		}
	}
	file, err := parser.Parse(tokens, 0, parser.AllowDuplicateMapKey())
	if err != nil {
		return storyboard.Storyboard{}, finish([]storyboard.Problem{syntaxProblem(err)})
	}
	docs := slices.DeleteFunc(file.Docs, func(doc *ast.DocumentNode) bool {
		_, directive := doc.Body.(*ast.DirectiveNode)
		return directive
	})
	if len(docs) > 1 {
		return storyboard.Storyboard{}, problemAt(place(docs[1].Body), oneDocument)
	}
	if len(docs) == 0 || docs[0].Body == nil || isNull(docs[0].Body) {
		return storyboard.Storyboard{}, emptyFile()
	}
	root := docs[0].Body

	d := &decoder{positions: map[string]location{}}
	d.rejectUnsupported(root)
	if len(d.problems) > 0 {
		return storyboard.Storyboard{}, finish(d.problems)
	}
	sb := d.storyboard(root)
	if len(d.problems) > 0 {
		return storyboard.Storyboard{}, finish(d.problems)
	}
	err = sb.Validate()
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
		loc := d.locate(p.Path, rootAt)
		p.Line, p.Column = loc.line, loc.column
		problems = append(problems, p)
	}
	return storyboard.Storyboard{}, finish(problems)
}

func unreadable(src string) (location, string, bool) {
	line, column := 1, 1
	for i := 0; i < len(src); {
		r, size := utf8.DecodeRuneInString(src[i:])
		switch {
		case r == utf8.RuneError && size <= 1:
			return location{line, column}, "the file is not UTF-8 text; save it as UTF-8", true
		case !printable(r):
			return location{line, column}, fmt.Sprintf("the file holds the control character %U; remove it", r), true
		}
		i += size
		column++
		if r == '\n' {
			line, column = line+1, 1
		}
	}
	return location{}, "", false
}

func printable(r rune) bool {
	switch {
	case r == '\t' || r == '\n' || r == '\r' || r == 0x85:
		return true
	case r >= 0x20 && r <= 0x7e:
		return true
	case r >= 0xa0 && r <= 0xd7ff, r >= 0xe000 && r <= 0xfffd, r >= 0x10000 && r <= 0x10ffff:
		return true
	}
	return false
}

func tooDeep(tokens token.Tokens) *token.Token {
	flow, line, onLine := 0, 0, 0
	for _, tk := range tokens {
		switch tk.Type {
		case token.SequenceStartType, token.MappingStartType:
			flow++
			if flow > maxNesting {
				return tk
			}
		case token.SequenceEndType, token.MappingEndType:
			flow = max(flow-1, 0)
		case token.SequenceEntryType, token.MappingKeyType, token.MappingValueType:
			if flow > 0 || tk.Position == nil {
				continue
			}
			if tk.Position.Line != line {
				line, onLine = tk.Position.Line, 0
			}
			onLine++
			if onLine > maxNesting {
				return tk
			}
		}
	}
	return nil
}

type keyRun struct {
	column int
	keys   int
}

func tooManyKeys(tokens token.Tokens) *token.Token {
	flow, line := 0, 0
	var runs []keyRun
	end := func(column int) {
		for len(runs) > 0 && runs[len(runs)-1].column > column {
			runs = runs[:len(runs)-1]
		}
	}
	for _, tk := range tokens {
		switch tk.Type {
		case token.SequenceStartType, token.MappingStartType:
			flow++
			continue
		case token.SequenceEndType, token.MappingEndType:
			flow = max(flow-1, 0)
			continue
		case token.CommentType:
			continue
		}
		if flow > 0 || tk.Position == nil {
			continue
		}
		if tk.Position.Line != line {
			line = tk.Position.Line
			end(tk.Position.Column)
		}
		if tk.Type != token.MappingValueType {
			continue
		}
		column := tk.Position.Column
		if tk.Prev != nil && tk.Prev.Position != nil {
			column = tk.Prev.Position.Column
		}
		end(column)
		if len(runs) == 0 || runs[len(runs)-1].column != column {
			runs = append(runs, keyRun{column: column})
		}
		runs[len(runs)-1].keys++
		if runs[len(runs)-1].keys > maxKeys {
			return tk
		}
	}
	return nil
}

func secondDocument(tokens token.Tokens) *token.Token {
	content := false
	directiveLine := 0
	for _, tk := range tokens {
		if tk.Type == token.DirectiveType && tk.Position != nil {
			directiveLine = tk.Position.Line
		}
		if directiveLine > 0 && tk.Position != nil && tk.Position.Line == directiveLine {
			continue
		}
		switch tk.Type {
		case token.CommentType, token.DocumentEndType:
		case token.DocumentHeaderType:
			if content {
				return tk
			}
		default:
			content = true
		}
	}
	return nil
}

func syntaxProblem(err error) storyboard.Problem {
	var msg string
	var loc location
	var tk *token.Token
	var located interface {
		GetMessage() string
		GetToken() *token.Token
	}
	if errors.As(err, &located) {
		msg = located.GetMessage()
		tk = located.GetToken()
		loc = at(tk)
	} else {
		msg = err.Error()
	}
	if utf8.RuneCountInString(msg) > maxSyntax {
		msg = string([]rune(msg)[:maxSyntax]) + "…"
	}
	msg = "the YAML cannot be read: " + msg
	if tk != nil && tabIndent(tk.Value) {
		msg += "; indent with spaces, YAML does not allow tabs"
	}
	return storyboard.Problem{Message: msg, Line: loc.line, Column: loc.column}
}

func tabIndent(value string) bool {
	lastLine := value[strings.LastIndexByte(value, '\n')+1:]
	return strings.HasPrefix(strings.TrimLeft(lastLine, " "), "\t")
}

func problemAt(loc location, message string) error {
	return &storyboard.Invalid{Problems: []storyboard.Problem{{Message: message, Line: loc.line, Column: loc.column}}}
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

func (d *decoder) rejectUnsupported(root ast.Node) {
	stack := []ast.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch n := n.(type) {
		case *ast.AliasNode:
			d.report("", n, "anchors and aliases are not allowed; write the value out")
		case *ast.AnchorNode:
			d.report("", n, "anchors and aliases are not allowed; write the value out")
			stack = append(stack, n.Value)
		case *ast.TagNode:
			d.report("", n, "tags such as %s are not allowed; write the value out", quote(n.Start.Value))
			stack = append(stack, n.Value)
		case *ast.MappingKeyNode:
			stack = append(stack, n.Value)
		case *ast.MappingNode:
			for i := len(n.Values) - 1; i >= 0; i-- {
				stack = append(stack, n.Values[i])
			}
		case *ast.MappingValueNode:
			stack = append(stack, n.Value, n.Key)
		case *ast.SequenceNode:
			for i := len(n.Values) - 1; i >= 0; i-- {
				stack = append(stack, n.Values[i])
			}
		}
	}
}

func (d *decoder) report(path string, n ast.Node, format string, args ...any) {
	loc := place(n)
	d.problems = append(d.problems, storyboard.Problem{Path: path, Message: fmt.Sprintf(format, args...), Line: loc.line, Column: loc.column})
}

func (d *decoder) mark(path string, n ast.Node) {
	if _, taken := d.positions[path]; !taken {
		d.positions[path] = place(n)
	}
}

func (d *decoder) locate(path string, root location) location {
	for {
		if loc, ok := d.positions[path]; ok {
			return loc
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

func isNull(n ast.Node) bool {
	return n == nil || n.Type() == ast.NullType
}

func scalar(n ast.Node) (string, bool) {
	switch n := n.(type) {
	case *ast.StringNode:
		return n.Value, true
	case *ast.LiteralNode:
		return n.Value.Value, true
	case *ast.IntegerNode, *ast.FloatNode, *ast.BoolNode, *ast.InfinityNode, *ast.NanNode, *ast.MergeKeyNode:
		return n.GetToken().Value, true
	}
	return "", false
}

func describe(n ast.Node) string {
	if isNull(n) {
		return "empty"
	}
	if _, ok := scalar(n); ok {
		return "text"
	}
	switch n.(type) {
	case *ast.SequenceNode:
		return "a list"
	case *ast.MappingNode, *ast.MappingKeyNode, *ast.MappingValueNode:
		return "a mapping"
	}
	return "something else"
}

func pairs(n ast.Node) ([]*ast.MappingValueNode, bool) {
	switch n := n.(type) {
	case *ast.MappingNode:
		return n.Values, true
	case *ast.MappingValueNode:
		return []*ast.MappingValueNode{n}, true
	}
	return nil, false
}

func (d *decoder) wrongType(path string, n ast.Node, subject string, want string) {
	d.report(path, n, "%s should be %s, but it is %s", subject, want, describe(n))
}

func (d *decoder) text(path string, subject string, n ast.Node) string {
	d.mark(path, n)
	if isNull(n) {
		return ""
	}
	value, ok := scalar(n)
	if !ok {
		d.wrongType(path, n, subject, "text")
		return ""
	}
	return value
}

func (d *decoder) list(path string, subject string, n ast.Node) []ast.Node {
	d.mark(path, n)
	if isNull(n) {
		return nil
	}
	seq, ok := n.(*ast.SequenceNode)
	if !ok {
		d.wrongType(path, n, subject, "a list")
		return nil
	}
	return seq.Values
}

func keyName(key ast.MapKeyNode) (string, bool) {
	if isNull(key) {
		return "", false
	}
	return scalar(key)
}

func (d *decoder) fields(entries []*ast.MappingValueNode, path string, allowed []string) map[string]ast.Node {
	out := map[string]ast.Node{}
	for _, entry := range entries {
		name, ok := keyName(entry.Key)
		if !ok {
			d.wrongType(path, entry.Key, "a key", "text")
			continue
		}
		switch _, seen := out[name]; {
		case !slices.Contains(allowed, name):
			if guess, ok := storyboard.Suggest(name, allowed); ok {
				d.report(join(path, name), entry.Key, "unknown key %s (did you mean %s?)", quote(name), quote(guess))
			} else {
				d.report(join(path, name), entry.Key, "unknown key %s", quote(name))
			}
		case seen:
			d.report(join(path, name), entry.Key, "%s is written twice", quote(name))
		default:
			out[name] = entry.Value
		}
	}
	return out
}

func (d *decoder) storyboard(root ast.Node) storyboard.Storyboard {
	var sb storyboard.Storyboard
	entries, ok := pairs(root)
	if !ok {
		d.wrongType("", root, "the storyboard", "a mapping with video, theme and scenes")
		return sb
	}
	f := d.fields(entries, "", []string{"video", "theme", "scenes"})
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

func (d *decoder) scene(path string, n ast.Node) storyboard.Scene {
	d.mark(path, n)
	var sc storyboard.Scene
	entries, ok := pairs(n)
	if !ok {
		d.wrongType(path, n, "a scene", "a mapping")
		return sc
	}
	var present []string
	for _, entry := range entries {
		if name, ok := keyName(entry.Key); ok && slices.Contains(kindKeys, name) && !slices.Contains(present, name) {
			present = append(present, name)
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
	f := d.fields(entries, path, allowed)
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

func (d *decoder) lanes(path string, n ast.Node) []storyboard.Lane {
	var lanes []storyboard.Lane
	for li, laneNode := range d.list(path, `"lanes"`, n) {
		lanePath := fmt.Sprintf("%s[%d]", path, li)
		d.mark(lanePath, laneNode)
		var lane storyboard.Lane
		seq, ok := laneNode.(*ast.SequenceNode)
		if !ok {
			d.wrongType(lanePath, laneNode, "a lane", "a list of nodes written id: Label")
			lanes = append(lanes, lane)
			continue
		}
		for ni, entry := range seq.Values {
			indexPath := fmt.Sprintf("%s[%d]", lanePath, ni)
			d.mark(indexPath, entry)
			entries, ok := pairs(entry)
			if !ok || len(entries) != 1 {
				d.report(indexPath, entry, "a node is written id: Label, as in cart: Cart")
				continue
			}
			id, ok := keyName(entries[0].Key)
			if !ok {
				d.report(indexPath, entry, "a node is written id: Label, as in cart: Cart")
				continue
			}
			idPath := lanePath + "." + id
			d.mark(idPath, entries[0].Key)
			lane.Nodes = append(lane.Nodes, storyboard.Node{ID: id, Label: d.text(idPath, "a node label", entries[0].Value)})
		}
		lanes = append(lanes, lane)
	}
	return lanes
}

func (d *decoder) groups(path string, n ast.Node) []storyboard.Group {
	var groups []storyboard.Group
	for gi, entry := range d.list(path, `"groups"`, n) {
		groupPath := fmt.Sprintf("%s[%d]", path, gi)
		d.mark(groupPath, entry)
		var g storyboard.Group
		entries, ok := pairs(entry)
		if !ok {
			d.wrongType(groupPath, entry, "a group", "a mapping with label and nodes")
			groups = append(groups, g)
			continue
		}
		f := d.fields(entries, groupPath, []string{"label", "nodes"})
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

func (d *decoder) steps(path string, n ast.Node) []storyboard.Step {
	var steps []storyboard.Step
	for si, entry := range d.list(path, `"steps"`, n) {
		stepPath := fmt.Sprintf("%s[%d]", path, si)
		d.mark(stepPath, entry)
		var st storyboard.Step
		entries, ok := pairs(entry)
		if !ok {
			d.wrongType(stepPath, entry, "a step", "a mapping with focus, say and hold")
			steps = append(steps, st)
			continue
		}
		f := d.fields(entries, stepPath, []string{"focus", "say", "hold"})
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

func (d *decoder) focus(path string, n ast.Node) []storyboard.Chain {
	if value, ok := scalar(n); ok {
		d.mark(path, n)
		d.mark(path+"[0]", n)
		return []storyboard.Chain{parseChain(value)}
	}
	var chains []storyboard.Chain
	for i, e := range d.list(path, `"focus"`, n) {
		chains = append(chains, parseChain(d.text(fmt.Sprintf("%s[%d]", path, i), "a focus chain", e)))
	}
	return chains
}

func (d *decoder) hold(path string, n ast.Node) time.Duration {
	d.mark(path, n)
	if isNull(n) {
		return 0
	}
	value, ok := scalar(n)
	if !ok {
		d.wrongType(path, n, `"hold"`, "a duration such as 2s")
		return 0
	}
	hold, err := time.ParseDuration(value)
	if err != nil {
		d.report(path, n, "the hold %s is not a duration; write it as 2s or 1500ms", quote(value))
		return 0
	}
	return hold
}
