package yamlspec_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/video"
	"github.com/pascalallen/reel/internal/reel/infrastructure/yamlspec"
)

var _ video.StoryboardSource = yamlspec.Source{}

const exampleYAML = `video: How an order is placed
theme: ink            # optional; ink (default) or paper
scenes:
  - title: Place an order in three steps
    note: From the cart to the warehouse.
  - flow: From cart to warehouse
    lanes:
      - [cart: Cart, checkout: Checkout, payment: Payment]
      - [orders: Order service, stock: Stock, ship: Shipping]
    groups:
      - {label: Fulfilment, nodes: [stock, ship]}
    edges: [cart>checkout>payment, payment>orders, orders>stock>ship]
    steps:
      - focus: [cart>checkout]
        say: The shopper checks out the cart.
      - focus: [checkout>payment, payment>orders]
        say: Payment is taken, then the order is recorded.
        hold: 2s
      - focus: [orders>stock>ship]
        say: Stock is reserved and the parcel ships.
  - points: What to remember
    items:
      - Payment comes before the order exists.
      - Stock is reserved, never assumed.
  - outro: That is the whole path.
    note: Read the code next.
`

func write(t *testing.T, doc string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "storyboard.yaml")
	require.NoError(t, os.WriteFile(path, []byte(doc), 0o600))
	return path
}

func load(t *testing.T, doc string) (storyboard.Storyboard, []storyboard.Problem) {
	t.Helper()
	sb, err := yamlspec.Source{}.Load(context.Background(), write(t, doc))
	if err == nil {
		return sb, nil
	}
	var invalid *storyboard.Invalid
	require.ErrorAs(t, err, &invalid, "a plain error: %v", err)
	require.NotEmpty(t, invalid.Problems)
	return storyboard.Storyboard{}, invalid.Problems
}

func locate(t *testing.T, doc string, needle string) (int, int) {
	t.Helper()
	at := strings.Index(doc, needle)
	require.GreaterOrEqual(t, at, 0, "%q is not in the document", needle)
	before := doc[:at]
	line := strings.Count(before, "\n") + 1
	column := len([]rune(before[strings.LastIndex(before, "\n")+1:])) + 1
	return line, column
}

func only(t *testing.T, problems []storyboard.Problem) storyboard.Problem {
	t.Helper()
	require.Len(t, problems, 1, "%v", problems)
	return problems[0]
}

func assertAt(t *testing.T, doc string, needle string, p storyboard.Problem) {
	t.Helper()
	line, column := locate(t, doc, needle)
	assert.Equal(t, [2]int{line, column}, [2]int{p.Line, p.Column}, "problem %q at %d:%d, want the position of %q", p.Message, p.Line, p.Column, needle)
}

func TestSourceLoad(t *testing.T) {
	t.Run("the worked example loads into the expected storyboard", func(t *testing.T) {
		sb, problems := load(t, exampleYAML)

		require.Empty(t, problems)
		assert.Equal(t, "How an order is placed", sb.Video)
		assert.Equal(t, storyboard.Ink, sb.Theme)
		require.Len(t, sb.Scenes, 4)
		assert.Equal(t, storyboard.Title, sb.Scenes[0].Kind)
		assert.Equal(t, "From the cart to the warehouse.", sb.Scenes[0].Note)
		flow := sb.Scenes[1]
		assert.Equal(t, storyboard.Flow, flow.Kind)
		assert.Equal(t, "From cart to warehouse", flow.Heading)
		require.Len(t, flow.Lanes, 2)
		assert.Equal(t, []storyboard.Node{{ID: "cart", Label: "Cart"}, {ID: "checkout", Label: "Checkout"}, {ID: "payment", Label: "Payment"}}, flow.Lanes[0].Nodes)
		assert.Equal(t, "Order service", flow.Lanes[1].Nodes[0].Label)
		assert.Equal(t, []storyboard.Group{{Label: "Fulfilment", Nodes: []string{"stock", "ship"}}}, flow.Groups)
		assert.Equal(t, []storyboard.Chain{{"cart", "checkout", "payment"}, {"payment", "orders"}, {"orders", "stock", "ship"}}, flow.Edges)
		require.Len(t, flow.Steps, 3)
		assert.Equal(t, []storyboard.Chain{{"checkout", "payment"}, {"payment", "orders"}}, flow.Steps[1].Focus)
		assert.Equal(t, 2*time.Second, flow.Steps[1].Hold)
		assert.Equal(t, time.Duration(0), flow.Steps[0].Hold)
		assert.Equal(t, []string{"Payment comes before the order exists.", "Stock is reserved, never assumed."}, sb.Scenes[2].Items)
		assert.Equal(t, storyboard.Outro, sb.Scenes[3].Kind)
		assert.Equal(t, "Read the code next.", sb.Scenes[3].Note)
	})

	t.Run("the theme defaults to ink and paper is accepted", func(t *testing.T) {
		sb, problems := load(t, strings.Replace(exampleYAML, "theme: ink ", "#", 1))
		require.Empty(t, problems)
		assert.Equal(t, storyboard.Ink, sb.Theme)

		sb, problems = load(t, strings.Replace(exampleYAML, "theme: ink", "theme: paper", 1))
		require.Empty(t, problems)
		assert.Equal(t, storyboard.Paper, sb.Theme)
	})

	t.Run("chains accept spaces around the arrow and a single focus may be a string", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "edges: [cart>checkout>payment,", "edges: [cart > checkout >payment,", 1)
		doc = strings.Replace(doc, "focus: [cart>checkout]", "focus: cart > checkout", 1)

		sb, problems := load(t, doc)

		require.Empty(t, problems)
		assert.Equal(t, storyboard.Chain{"cart", "checkout", "payment"}, sb.Scenes[1].Edges[0])
		assert.Equal(t, []storyboard.Chain{{"cart", "checkout"}}, sb.Scenes[1].Steps[0].Focus)
	})

	t.Run("a hold may be written in milliseconds", func(t *testing.T) {
		sb, problems := load(t, strings.Replace(exampleYAML, "hold: 2s", "hold: 1500ms", 1))

		require.Empty(t, problems)
		assert.Equal(t, 1500*time.Millisecond, sb.Scenes[1].Steps[1].Hold)
	})

	t.Run("a missing file is a plain wrapped error", func(t *testing.T) {
		_, err := yamlspec.Source{}.Load(context.Background(), filepath.Join(t.TempDir(), "absent.yaml"))

		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
		var invalid *storyboard.Invalid
		assert.NotErrorAs(t, err, &invalid)
	})

	t.Run("a directory is a plain error", func(t *testing.T) {
		_, err := yamlspec.Source{}.Load(context.Background(), t.TempDir())

		require.Error(t, err)
		var invalid *storyboard.Invalid
		assert.NotErrorAs(t, err, &invalid)
	})

	t.Run("a path that is not a regular file fails fast and never blocks or reads without bound", func(t *testing.T) {
		dir := t.TempDir()
		fifo := filepath.Join(dir, "pipe.yaml")
		require.NoError(t, syscall.Mkfifo(fifo, 0o600))
		link := func(name string, target string) string {
			path := filepath.Join(dir, name)
			require.NoError(t, os.Symlink(target, path))
			return path
		}
		cases := map[string]string{
			"a fifo with no writer":    fifo,
			"a directory":              dir,
			"a character device":       "/dev/zero",
			"a symlink to a fifo":      link("to-fifo.yaml", fifo),
			"a symlink to a directory": link("to-dir.yaml", dir),
			"a symlink to a device":    link("to-zero.yaml", "/dev/zero"),
			"a dangling symlink":       link("dangling.yaml", filepath.Join(dir, "absent")),
			"a symlink loop":           link("loop.yaml", filepath.Join(dir, "loop.yaml")),
		}
		for name, path := range cases {
			done := make(chan error, 1)
			go func() {
				_, err := yamlspec.Source{}.Load(context.Background(), path)
				done <- err
			}()

			select {
			case err := <-done:
				require.Error(t, err, name)
				var invalid *storyboard.Invalid
				assert.NotErrorAs(t, err, &invalid, name)
			case <-time.After(5 * time.Second):
				t.Fatalf("%s: Load did not return", name)
			}
		}
	})

	t.Run("a symlink to a regular file is read", func(t *testing.T) {
		target := write(t, exampleYAML)
		link := filepath.Join(t.TempDir(), "link.yaml")
		require.NoError(t, os.Symlink(target, link))

		sb, err := yamlspec.Source{}.Load(context.Background(), link)

		require.NoError(t, err)
		assert.Len(t, sb.Scenes, 4)
	})

	t.Run("a cancelled context stops the load", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := yamlspec.Source{}.Load(ctx, write(t, exampleYAML))

		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestSourcePositions(t *testing.T) {
	cases := []struct {
		name   string
		doc    string
		needle string
		path   string
	}{
		{
			name:   "the video title",
			doc:    strings.Replace(exampleYAML, "How an order is placed", strings.Repeat("v", 81), 1),
			needle: strings.Repeat("v", 81),
			path:   "video",
		},
		{
			name:   "the theme",
			doc:    strings.Replace(exampleYAML, "theme: ink", "theme: dark", 1),
			needle: "dark",
			path:   "theme",
		},
		{
			name:   "a scene heading",
			doc:    strings.Replace(exampleYAML, "From cart to warehouse", strings.Repeat("h", 61), 1),
			needle: strings.Repeat("h", 61),
			path:   "scenes[1].flow",
		},
		{
			name:   "a scene note",
			doc:    strings.Replace(exampleYAML, "Read the code next.", strings.Repeat("n", 121), 1),
			needle: strings.Repeat("n", 121),
			path:   "scenes[3].note",
		},
		{
			name:   "a node by id",
			doc:    strings.Replace(exampleYAML, "checkout: Checkout", "checkout: "+strings.Repeat("l", 25), 1),
			needle: "checkout: " + strings.Repeat("l", 25),
			path:   "scenes[1].lanes[0].checkout",
		},
		{
			name:   "a node whose id is unusable",
			doc:    strings.Replace(strings.Replace(exampleYAML, "payment: Payment", "Pay: Payment", 1), "payment", "pay", -1),
			needle: "Pay: Payment",
			path:   "scenes[1].lanes[0][2]",
		},
		{
			name:   "a group label",
			doc:    strings.Replace(exampleYAML, "label: Fulfilment", "label: "+strings.Repeat("g", 29), 1),
			needle: strings.Repeat("g", 29),
			path:   "scenes[1].groups[0].label",
		},
		{
			name:   "a group node",
			doc:    strings.Replace(exampleYAML, "nodes: [stock, ship]", "nodes: [stock, shipp]", 1),
			needle: "shipp",
			path:   "scenes[1].groups[0].nodes[1]",
		},
		{
			name:   "an edge",
			doc:    strings.Replace(exampleYAML, "payment>orders,", "payment>ordes,", 1),
			needle: "payment>ordes",
			path:   "scenes[1].edges[1]",
		},
		{
			name:   "a focus chain",
			doc:    strings.Replace(exampleYAML, "focus: [cart>checkout]", "focus: [cart>checkot]", 1),
			needle: "cart>checkot",
			path:   "scenes[1].steps[0].focus[0]",
		},
		{
			name:   "the second chain of a focus",
			doc:    strings.Replace(exampleYAML, "payment>orders]", "payment>stock]", 1),
			needle: "payment>stock",
			path:   "scenes[1].steps[1].focus[1]",
		},
		{
			name:   "a caption",
			doc:    strings.Replace(exampleYAML, "Stock is reserved and the parcel ships.", strings.Repeat("c", 121), 1),
			needle: strings.Repeat("c", 121),
			path:   "scenes[1].steps[2].say",
		},
		{
			name:   "a hold",
			doc:    strings.Replace(exampleYAML, "hold: 2s", "hold: 11s", 1),
			needle: "11s",
			path:   "scenes[1].steps[1].hold",
		},
		{
			name:   "a points item",
			doc:    strings.Replace(exampleYAML, "Stock is reserved, never assumed.", strings.Repeat("i", 91), 1),
			needle: strings.Repeat("i", 91),
			path:   "scenes[2].items[1]",
		},
		{
			name:   "a flow with too many steps is reported at the steps",
			doc:    exampleYAML + "  - flow: Extra\n    lanes: [[a: A]]\n    steps: []\n",
			needle: "[]",
			path:   "scenes[4].steps",
		},
		{
			name:   "a scene of the wrong kind of content",
			doc:    strings.Replace(exampleYAML, "scenes:\n", "scenes:\n  - {title: ' '}\n", 1),
			needle: "' '",
			path:   "scenes[0].title",
		},
		{
			name:   "a node that no step focuses",
			doc:    strings.Replace(exampleYAML, "focus: [orders>stock>ship]", "focus: [orders>stock]", 1),
			needle: "ship: Shipping",
			path:   "scenes[1].lanes[1].ship",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+" is reported at its own line and column", func(t *testing.T) {
			_, problems := load(t, tc.doc)

			var got *storyboard.Problem
			for i := range problems {
				if problems[i].Path == tc.path {
					got = &problems[i]
				}
			}
			require.NotNil(t, got, "no problem at %s in %v", tc.path, problems)
			assertAt(t, tc.doc, tc.needle, *got)
			assert.NotEmpty(t, got.Message)
		})
	}

	t.Run("a missing video is reported at the start of the document", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "video: How an order is placed\n", "", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "video", p.Path)
		assertAt(t, doc, "theme: ink", p)
	})

	t.Run("a step without a caption is reported at the step", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "        say: The shopper checks out the cart.\n", "", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "scenes[1].steps[0].say", p.Path)
		assertAt(t, doc, "focus: [cart>checkout]", p)
	})

	t.Run("problems are listed in the order of the document, not of the checks", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "theme: ink", "theme: dark", 1)
		doc = strings.Replace(doc, "video: How an order is placed\n", "", 1) + "video: \"\"\n"

		_, problems := load(t, doc)

		require.Len(t, problems, 2)
		assert.Equal(t, "theme", problems[0].Path)
		assert.Equal(t, "video", problems[1].Path)
		assert.Less(t, problems[0].Line, problems[1].Line)
	})

	t.Run("problems at one position keep the order the rules found them", func(t *testing.T) {
		cycle := []string{"a", "c", "b"}
		chain := "a"
		for i := 1; i < 20; i++ {
			chain += ">" + cycle[i%3]
		}
		doc := "video: v\nscenes:\n  - flow: f\n    lanes: [[a: A, b: B, c: C]]\n    edges: [" + chain + "]\n    steps:\n      - {focus: [a, b, c], say: s}\n"

		_, problems := load(t, doc)

		require.Len(t, problems, 17)
		assert.Equal(t, `the edge "a>c" skips a node; an edge joins neighbouring nodes in a lane`, problems[0].Message)
		pairs := []string{"a>c", "c>b", "b>a"}
		for i, p := range problems {
			assert.Equal(t, [2]int{problems[0].Line, problems[0].Column}, [2]int{p.Line, p.Column})
			if i > 0 {
				assert.Equal(t, `the edge "`+pairs[(i-1)%3]+`" is declared twice`, p.Message, "problem %d", i)
			}
		}
	})

	t.Run("several mistakes in one file are all reported with lines", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "payment>orders,", "payment>ordes,", 1)
		doc = strings.Replace(doc, "theme: ink", "theme: dark", 1)
		doc = strings.Replace(doc, "hold: 2s", "hold: 11s", 1)

		_, problems := load(t, doc)

		require.Len(t, problems, 4)
		for i := 1; i < len(problems); i++ {
			assert.Less(t, problems[i-1].Line, problems[i].Line)
		}
		assert.Contains(t, problems[1].Message, `did you mean "orders"`)
		assert.Contains(t, problems[2].Message, `no edge goes from "payment" to "orders"`)
	})
}

func TestSourceShape(t *testing.T) {
	t.Run("an unknown key gets a suggestion", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "theme: ink", "thme: ink", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `unknown key "thme" (did you mean "theme"?)`, p.Message)
		assertAt(t, doc, "thme", p)
	})

	t.Run("an unknown key in a scene is suggested from that scene's keys", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "    lanes:\n", "    lnaes:\n", 1)

		_, problems := load(t, doc)

		require.NotEmpty(t, problems)
		assert.Equal(t, `unknown key "lnaes" (did you mean "lanes"?)`, problems[0].Message)
		assertAt(t, doc, "lnaes", problems[0])
	})

	t.Run("a key of another kind of scene is unknown here", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "    note: From the cart to the warehouse.\n", "    lanes: [[a: A]]\n", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `unknown key "lanes"`, p.Message)
		assertAt(t, doc, "lanes: [[a: A]]", p)
	})

	t.Run("an unknown key with nothing close has no suggestion", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "theme: ink", "colour: ink", 1)

		_, problems := load(t, doc)

		assert.Equal(t, `unknown key "colour"`, only(t, problems).Message)
	})

	t.Run("a key written twice is reported at the second", func(t *testing.T) {
		doc := exampleYAML + "video: Again\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `"video" is written twice`, p.Message)
		line, _ := locate(t, doc, "video: Again")
		assert.Equal(t, line, p.Line)
	})

	t.Run("a list where text is expected is a wrong type with its position", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "video: How an order is placed", "video: [a, b]", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `"video" should be text, but it is a list`, p.Message)
		assertAt(t, doc, "[a, b]", p)
	})

	t.Run("a mapping where text is expected is a wrong type", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "say: The shopper checks out the cart.", "say: {a: b}", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `"say" should be text, but it is a mapping`, p.Message)
	})

	t.Run("a scalar where a list is expected is a wrong type", func(t *testing.T) {
		for _, key := range []string{"scenes", "edges", "steps", "groups", "lanes", "items"} {
			doc := exampleYAML
			switch key {
			case "scenes":
				doc = "video: v\nscenes: nope\n"
			case "items":
				doc = strings.Replace(doc, "    items:\n      - Payment comes before the order exists.\n      - Stock is reserved, never assumed.\n", "    items: nope\n", 1)
			default:
				doc = strings.Replace(doc, "    "+key+":", "    "+key+": nope\n    ignored:", 1)
			}

			_, problems := load(t, doc)

			require.NotEmpty(t, problems, key)
			assert.Contains(t, problems[0].Message, `"`+key+`" should be a list, but it is text`, key)
			assertAt(t, doc, "nope", problems[0])
		}
	})

	t.Run("a scene that is not a mapping is a wrong type", func(t *testing.T) {
		doc := "video: v\nscenes:\n  - just text\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a scene should be a mapping, but it is text", p.Message)
		assertAt(t, doc, "just text", p)
	})

	t.Run("a scene with none of the kinds is reported at the scene", func(t *testing.T) {
		doc := "video: v\nscenes:\n  - note: hello\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a scene needs exactly one of title, flow, points or outro; this one has none", p.Message)
		assertAt(t, doc, "note: hello", p)
	})

	t.Run("a scene with two of the kinds names them", func(t *testing.T) {
		doc := "video: v\nscenes:\n  - title: a\n    outro: b\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a scene needs exactly one of title, flow, points or outro; this one has title and outro", p.Message)
	})

	t.Run("a lane entry that is not id: Label is reported by position in the lane", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "[cart: Cart, checkout: Checkout, payment: Payment]", "[cart: Cart, checkout, payment: Payment]", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "scenes[1].lanes[0][1]", p.Path)
		assert.Equal(t, "a node is written id: Label, as in cart: Cart", p.Message)
		assertAt(t, doc, "checkout, payment", p)
	})

	t.Run("a lane entry with two pairs is not a node", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "[cart: Cart, checkout: Checkout, payment: Payment]", "[{cart: Cart, checkout: Checkout}, payment: Payment]", 1)

		_, problems := load(t, doc)

		assert.Equal(t, "scenes[1].lanes[0][0]", only(t, problems).Path)
	})

	t.Run("a lane that is not a list is reported", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "      - [cart: Cart, checkout: Checkout, payment: Payment]\n", "      - cart\n", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a lane should be a list of nodes written id: Label, but it is text", p.Message)
	})

	t.Run("a hold that is not a duration is reported at the hold", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "hold: 2s", "hold: 2 seconds", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `the hold "2 seconds" is not a duration; write it as 2s or 1500ms`, p.Message)
		assertAt(t, doc, "2 seconds", p)
	})

	t.Run("a hold with no unit is reported", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "hold: 2s", "hold: 2", 1)

		_, problems := load(t, doc)

		assert.Contains(t, only(t, problems).Message, `the hold "2" is not a duration`)
	})

	t.Run("a tilde or null literal is blank, not the text of that literal", func(t *testing.T) {
		for _, literal := range []string{"~", "null"} {
			_, problems := load(t, strings.Replace(exampleYAML, "video: How an order is placed", "video: "+literal, 1))

			assert.Equal(t, "the video needs a title", only(t, problems).Message, literal)
		}
	})

	t.Run("an empty hold means no hold", func(t *testing.T) {
		sb, problems := load(t, strings.Replace(exampleYAML, "hold: 2s", "hold:", 1))

		require.Empty(t, problems)
		assert.Equal(t, time.Duration(0), sb.Scenes[1].Steps[1].Hold)
	})

	t.Run("a scene that repeats its kind key names the repeat, not a second kind", func(t *testing.T) {
		doc := "video: v\nscenes:\n  - title: a\n    title: b\n"

		_, problems := load(t, doc)

		assert.Equal(t, `"title" is written twice`, only(t, problems).Message)
	})

	t.Run("a null where text is expected is treated as blank, not as a crash", func(t *testing.T) {
		doc := strings.Replace(exampleYAML, "video: How an order is placed", "video:", 1)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "the video needs a title", p.Message)
		assert.Equal(t, 1, p.Line)
	})
}

func TestSourceInput(t *testing.T) {
	t.Run("an empty file is reported at line one", func(t *testing.T) {
		for _, doc := range []string{"", "\n\n", "# only a comment\n"} {
			_, problems := load(t, doc)

			p := only(t, problems)
			assert.Equal(t, "the file is empty; a storyboard needs video and scenes", p.Message)
			assert.Equal(t, [2]int{1, 1}, [2]int{p.Line, p.Column})
		}
	})

	t.Run("a file over one mebibyte is refused before it is parsed", func(t *testing.T) {
		doc := "video: v\nscenes: []\n# " + strings.Repeat("x", 2<<20) + "\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "the file is larger than 1 MiB; a storyboard is a short file", p.Message)
		assert.Equal(t, [2]int{1, 1}, [2]int{p.Line, p.Column})
	})

	t.Run("a file of exactly one mebibyte is read", func(t *testing.T) {
		head := "video: v\nscenes: []\n# "
		doc := head + strings.Repeat("x", 1<<20-len(head)-1) + "\n"
		require.Len(t, doc, 1<<20)

		_, problems := load(t, doc)

		assert.NotContains(t, only(t, problems).Message, "1 MiB")
	})

	t.Run("tab indentation is reported with a line", func(t *testing.T) {
		doc := "video: v\nscenes:\n\t- title: a\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, 3, p.Line)
		assert.Contains(t, p.Message, "the YAML cannot be read")
		assert.Contains(t, p.Message, "indent with spaces")
	})

	t.Run("malformed yaml is reported at the value the parser cannot read as a key", func(t *testing.T) {
		doc := "video: v\nscenes: a\n  more: x\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, [2]int{2, 9}, [2]int{p.Line, p.Column})
		assert.Contains(t, p.Message, "the YAML cannot be read")
	})

	t.Run("an anchor and an alias are each reported", func(t *testing.T) {
		doc := "video: &v How\nscenes:\n  - title: *v\n"

		_, problems := load(t, doc)

		require.Len(t, problems, 2)
		assert.Equal(t, "anchors and aliases are not allowed; write the value out", problems[0].Message)
		assertAt(t, doc, "&v", problems[0])
		assertAt(t, doc, "*v", problems[1])
	})

	t.Run("a second document is refused at its start", func(t *testing.T) {
		doc := exampleYAML + "---\nvideo: second\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `a storyboard is one YAML document; remove everything after the first "---"`, p.Message)
		assertAt(t, doc, "---\nvideo: second", p)
	})

	t.Run("a root that is a list is reported", func(t *testing.T) {
		_, problems := load(t, "- a\n- b\n")

		p := only(t, problems)
		assert.Equal(t, "the storyboard should be a mapping with video, theme and scenes, but it is a list", p.Message)
	})

	t.Run("a syntax error is reported at the line and column the parser gives, far from the top", func(t *testing.T) {
		flowSpan := "  - flow: Spanning\n    lanes:\n      - [a: A,\n         b: B]\n    edges: [a>b]\n    steps:\n      - focus: a>b\n        say: Fine.\n      - focus: a\n        say: Also fine.\n"
		cases := []struct {
			name    string
			mistake string
			line    int
			column  int
			message string
		}{
			{"a line indented one space short", "  - flow: Bad\n    lanes: [[a: A]]\n    steps:\n      - focus: a\n       say: Short.\n", 5, 8, "the YAML cannot be read"},
			{"a tab in the indentation", "  - flow: Bad\n    lanes: [[a: A]]\n    steps:\n\t- focus: a\n", 4, 1, "indent with spaces"},
			{"a tab after spaces", "  - flow: Bad\n    lanes: [[a: A]]\n    steps:\n  \t- focus: a\n", 4, 3, "indent with spaces"},
			{"an unclosed square bracket, at the first token that cannot continue the list", "  - flow: Bad\n    lanes:\n      - [a: A, b: B # note ]\n    edges: [a>b]\n", 4, 5, "the YAML cannot be read"},
			{"an unclosed square bracket at the end of the line, at the next line", "  - flow: Bad\n    edges: [a>b\n    steps: []\n", 3, 5, "the YAML cannot be read"},
			{"an unclosed curly bracket, at the first token that cannot continue the mapping", "  - flow: Bad\n    groups:\n      - {label: G, nodes: [a]\n    steps: []\n", 4, 5, "the YAML cannot be read"},
			{"an unclosed double quote", "  - flow: Bad\n    steps:\n      - say: \"never closed\n        focus: a\n", 3, 14, "the YAML cannot be read"},
			{"an unclosed single quote after a dash", "  - points: Bad\n    items:\n      - 'never closed\n", 3, 9, "the YAML cannot be read"},
			{"a quote right after an opening bracket", "  - flow: Bad\n    edges: [\"a>b\n", 2, 13, "the YAML cannot be read"},
			{"a second colon in a plain value, at the value that cannot be a key", "  - flow: Bad\n    steps:\n      - say: The order: placed\n", 3, 14, "the YAML cannot be read"},
			{"a colon after a key that already has a value, at that value", "  - flow: Bad: worse\n", 1, 11, "the YAML cannot be read"},
			{"a list item followed by a key, at the item", "  - flow: Bad\n    lanes: [[a: A]]\n  - note\n    edges: []\n", 3, 5, "the YAML cannot be read"},
		}
		head := strings.TrimSuffix(exampleYAML, "\n") + "\n" + flowSpan
		headLines := strings.Count(head, "\n")
		for _, tc := range cases {
			_, problems := load(t, head+tc.mistake)

			p := only(t, problems)
			assert.Equal(t, [2]int{headLines + tc.line, tc.column}, [2]int{p.Line, p.Column}, "%s: %s", tc.name, p.Message)
			assert.Contains(t, p.Message, tc.message, tc.name)
		}
	})

	t.Run("a syntax error after a valid multi-line flow is not blamed on the flow", func(t *testing.T) {
		doc := "video: v\nscenes:\n  - flow: A\n    edges: [a>b,\n      b>c]\n  - flow: B\n    edges: [a>b\n    steps: []\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, [2]int{8, 5}, [2]int{p.Line, p.Column})
	})

	t.Run("a syntax error in a document of a thousand lines is found quickly", func(t *testing.T) {
		doc := "video: v\nscenes:\n" + strings.Repeat("  - outro: x\n", 1500) + "  - flow: B\n    edges: [a>b\n    steps: []\n"

		start := time.Now()
		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, [2]int{1505, 5}, [2]int{p.Line, p.Column})
		assert.Less(t, time.Since(start), slowdown*time.Second)
	})

	t.Run("a syntax error inside a very large document is found within the time budget", func(t *testing.T) {
		doc := "video: v\nscenes:\n" + strings.Repeat("  - outro: x\n", 40000) + "  - flow: B\n    edges: [a>b\n"
		require.Less(t, len(doc), 1<<20)

		start := time.Now()
		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, 40004, p.Line)
		assert.Less(t, time.Since(start), 2*slowdown*time.Second)
	})

	t.Run("a second document with a syntax error is refused at its marker", func(t *testing.T) {
		doc := exampleYAML + "---\nvideo: [a\nscenes: []\nmore: x\nmore2: y\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `a storyboard is one YAML document; remove everything after the first "---"`, p.Message)
		assert.Equal(t, [2]int{strings.Count(exampleYAML, "\n") + 1, 1}, [2]int{p.Line, p.Column})
	})

	t.Run("a very deeply nested document is an error, not a stack overflow", func(t *testing.T) {
		doc := "video: v\nscenes: " + strings.Repeat("[", 200000) + strings.Repeat("]", 200000) + "\n"

		_, problems := load(t, doc)

		require.NotEmpty(t, problems)
	})

	t.Run("nesting inside the document is reported where the scene should be", func(t *testing.T) {
		doc := "video: v\nscenes: " + strings.Repeat("[", 500) + strings.Repeat("]", 500) + "\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a scene should be a mapping, but it is a list", p.Message)
	})

	t.Run("a long run of scenes is bounded by the limit message, not by the file", func(t *testing.T) {
		doc := "video: v\nscenes:\n" + strings.Repeat("  - outro: x\n", 5000)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a storyboard needs 1 to 12 scenes; this one has 5000", p.Message)
		assert.Equal(t, "scenes", p.Path)
	})

	t.Run("a document that is only a marker is an empty file", func(t *testing.T) {
		_, problems := load(t, "---\n")

		assert.Equal(t, "the file is empty; a storyboard needs video and scenes", only(t, problems).Message)
	})

	t.Run("more than a hundred problems are cut off with a count", func(t *testing.T) {
		scene := "  - flow: f\n    lanes:\n      - [a: '', b: '', c: '', d: '', e: '', f: '']\n      - [g: '', h: '', i: '', j: '', k: '', l: '']\n      - [m: '', n: '', o: '', p: '', q: '', r: '']\n"
		doc := "video: v\nscenes:\n" + strings.Repeat(scene, 12)

		_, problems := load(t, doc)

		require.Len(t, problems, 101)
		last := problems[len(problems)-1]
		assert.Equal(t, "128 more problems are not shown", last.Message)
		assert.Equal(t, problems[len(problems)-2].Line, last.Line)
	})

	t.Run("a lane of twenty thousand nodes with as many unknown edges is refused quickly", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("video: v\nscenes:\n  - flow: f\n    lanes:\n      - [")
		for i := 0; i < 20000; i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "n%d: N", i)
		}
		b.WriteString("]\n    edges: [")
		for i := 0; i < 20000; i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "x%d>y%d", i, i)
		}
		b.WriteString("]\n")
		require.Less(t, b.Len(), 1<<20)

		start := time.Now()
		_, problems := load(t, b.String())

		assert.Equal(t, "lane 1 needs 1 to 6 nodes; it has 20000", problems[0].Message)
		assert.Less(t, time.Since(start), slowdown*time.Second)
	})

	t.Run("invalid utf-8 is reported, not a crash", func(t *testing.T) {
		_, problems := load(t, "video: \xff\xfe\nscenes: []\n")

		require.NotEmpty(t, problems)
	})
}
