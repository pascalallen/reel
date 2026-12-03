package storyboard_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

func node(id string, label string) storyboard.Node {
	return storyboard.Node{ID: id, Label: label}
}

func orderFlow() storyboard.Scene {
	return storyboard.Scene{
		Kind:    storyboard.Flow,
		Heading: "From cart to warehouse",
		Lanes: []storyboard.Lane{
			{Nodes: []storyboard.Node{node("cart", "Cart"), node("checkout", "Checkout"), node("payment", "Payment")}},
			{Nodes: []storyboard.Node{node("orders", "Order service"), node("stock", "Stock"), node("ship", "Shipping")}},
		},
		Groups: []storyboard.Group{{Label: "Fulfilment", Nodes: []string{"stock", "ship"}}},
		Edges: []storyboard.Chain{
			{"cart", "checkout", "payment"},
			{"payment", "orders"},
			{"orders", "stock", "ship"},
		},
		Steps: []storyboard.Step{
			{Focus: []storyboard.Chain{{"cart", "checkout"}}, Say: "The shopper checks out the cart."},
			{
				Focus: []storyboard.Chain{{"checkout", "payment"}, {"payment", "orders"}},
				Say:   "Payment is taken, then the order is recorded.",
				Hold:  2 * time.Second,
			},
			{Focus: []storyboard.Chain{{"orders", "stock", "ship"}}, Say: "Stock is reserved and the parcel ships."},
		},
	}
}

func example() storyboard.Storyboard {
	return storyboard.Storyboard{
		Video: "How an order is placed",
		Theme: storyboard.Ink,
		Scenes: []storyboard.Scene{
			{Kind: storyboard.Title, Heading: "Place an order in three steps", Note: "From the cart to the warehouse."},
			orderFlow(),
			{
				Kind:    storyboard.Points,
				Heading: "What to remember",
				Items:   []string{"Payment comes before the order exists.", "Stock is reserved, never assumed."},
			},
			{Kind: storyboard.Outro, Heading: "That is the whole path.", Note: "Read the code next."},
		},
	}
}

func problems(t *testing.T, sb storyboard.Storyboard) []storyboard.Problem {
	t.Helper()
	err := sb.Validate()
	require.Error(t, err)
	var invalid *storyboard.Invalid
	require.ErrorAs(t, err, &invalid)
	return invalid.Problems
}

func onlyProblem(t *testing.T, sb storyboard.Storyboard, path string, message string) {
	t.Helper()
	got := problems(t, sb)
	require.Len(t, got, 1, "%v", got)
	assert.Equal(t, path, got[0].Path)
	assert.Equal(t, message, got[0].Message)
}

func flowOf(mutate func(s *storyboard.Scene)) storyboard.Storyboard {
	sb := example()
	mutate(&sb.Scenes[1])
	return sb
}

func TestValidate(t *testing.T) {
	t.Run("the worked example is valid", func(t *testing.T) {
		assert.NoError(t, example().Validate())
	})

	t.Run("a valid storyboard returns a nil error, not a typed nil", func(t *testing.T) {
		err := example().Validate()

		assert.True(t, err == nil)
	})

	t.Run("the video", func(t *testing.T) {
		t.Run("a blank video is rejected", func(t *testing.T) {
			sb := example()
			sb.Video = "  "

			onlyProblem(t, sb, "video", "the video needs a title")
		})

		t.Run("a video longer than the limit is rejected with its length", func(t *testing.T) {
			sb := example()
			sb.Video = strings.Repeat("v", storyboard.MaxVideo+1)

			onlyProblem(t, sb, "video", `the video title "`+strings.Repeat("v", 40)+`…" is 81 characters; the limit is 80`)
		})

		t.Run("a video exactly at the limit is accepted", func(t *testing.T) {
			sb := example()
			sb.Video = strings.Repeat("v", storyboard.MaxVideo)

			assert.NoError(t, sb.Validate())
		})

		t.Run("length counts runes, not bytes", func(t *testing.T) {
			sb := example()
			sb.Video = strings.Repeat("é", storyboard.MaxVideo)

			assert.NoError(t, sb.Validate())
		})

		t.Run("an unknown theme is rejected", func(t *testing.T) {
			sb := example()
			sb.Theme = "dark"

			onlyProblem(t, sb, "theme", `the theme is "dark"; use "ink" or "paper"`)
		})

		t.Run("the paper theme is accepted", func(t *testing.T) {
			sb := example()
			sb.Theme = storyboard.Paper

			assert.NoError(t, sb.Validate())
		})
	})

	t.Run("every limit accepts exactly its maximum", func(t *testing.T) {
		t.Run("twelve scenes", func(t *testing.T) {
			sb := example()
			sb.Scenes = nil
			for i := 0; i < storyboard.MaxScenes; i++ {
				sb.Scenes = append(sb.Scenes, storyboard.Scene{Kind: storyboard.Outro, Heading: "End"})
			}

			assert.NoError(t, sb.Validate())
		})

		t.Run("three lanes of six nodes, four groups, twelve steps and five items", func(t *testing.T) {
			sb := example()
			flow := storyboard.Scene{Kind: storyboard.Flow, Heading: "Big"}
			var all []storyboard.Chain
			for l := 0; l < storyboard.MaxLanes; l++ {
				lane := storyboard.Lane{}
				for n := 0; n < storyboard.MaxNodesPerLane; n++ {
					id := string(rune('a'+l)) + string(rune('a'+n))
					lane.Nodes = append(lane.Nodes, node(id, id))
					all = append(all, storyboard.Chain{id})
				}
				flow.Lanes = append(flow.Lanes, lane)
			}
			for g := 0; g < storyboard.MaxGroups; g++ {
				flow.Groups = append(flow.Groups, storyboard.Group{Label: "G", Nodes: []string{flow.Lanes[0].Nodes[g].ID}})
			}
			for s := 0; s < storyboard.MaxSteps; s++ {
				flow.Steps = append(flow.Steps, storyboard.Step{Focus: all, Say: "Step."})
			}
			sb.Scenes[1] = flow
			sb.Scenes[2].Items = []string{"a", "b", "c", "d", "e"}

			assert.NoError(t, sb.Validate())
		})
	})

	t.Run("the scenes", func(t *testing.T) {
		t.Run("a storyboard without scenes is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes = nil

			onlyProblem(t, sb, "scenes", "a storyboard needs 1 to 12 scenes; this one has 0")
		})

		t.Run("more scenes than the limit are rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes = nil
			for i := 0; i < storyboard.MaxScenes+1; i++ {
				sb.Scenes = append(sb.Scenes, storyboard.Scene{Kind: storyboard.Outro, Heading: "End"})
			}

			onlyProblem(t, sb, "scenes", "a storyboard needs 1 to 12 scenes; this one has 13")
		})

		t.Run("a scene of unknown kind is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[0].Kind = 0

			onlyProblem(t, sb, "scenes[0]", "the scene has no known kind; use title, flow, points or outro")
		})

		t.Run("a blank heading is rejected and named by the scene's kind", func(t *testing.T) {
			sb := example()
			sb.Scenes[1].Heading = ""

			onlyProblem(t, sb, "scenes[1].flow", "the flow scene needs a heading")
		})

		t.Run("a heading longer than the limit is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[2].Heading = strings.Repeat("h", storyboard.MaxHeading+1)

			onlyProblem(t, sb, "scenes[2].points", `the heading "`+strings.Repeat("h", 40)+`…" is 61 characters; the limit is 60`)
		})

		t.Run("a title scene note longer than the limit is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[0].Note = strings.Repeat("n", storyboard.MaxNote+1)

			onlyProblem(t, sb, "scenes[0].note", `the note "`+strings.Repeat("n", 40)+`…" is 121 characters; the limit is 120`)
		})

		t.Run("an outro note longer than the limit is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[3].Note = strings.Repeat("n", storyboard.MaxNote+1)

			got := problems(t, sb)
			require.Len(t, got, 1)
			assert.Equal(t, "scenes[3].note", got[0].Path)
		})

		t.Run("a title scene may not hold lanes", func(t *testing.T) {
			sb := example()
			sb.Scenes[0].Lanes = []storyboard.Lane{{Nodes: []storyboard.Node{node("a", "A")}}}

			onlyProblem(t, sb, "scenes[0].lanes", "a title scene has no lanes")
		})

		t.Run("an outro may not hold groups, edges, steps or items", func(t *testing.T) {
			sb := example()
			sb.Scenes[3].Groups = []storyboard.Group{{Label: "G", Nodes: []string{"a"}}}
			sb.Scenes[3].Edges = []storyboard.Chain{{"a", "b"}}
			sb.Scenes[3].Steps = []storyboard.Step{{Say: "x"}}
			sb.Scenes[3].Items = []string{"x"}

			got := problems(t, sb)
			var paths []string
			for _, p := range got {
				paths = append(paths, p.Path)
			}
			assert.Equal(t, []string{"scenes[3].groups", "scenes[3].edges", "scenes[3].steps", "scenes[3].items"}, paths)
			assert.Equal(t, "an outro scene has no steps", got[2].Message)
		})

		t.Run("a points scene may not hold a note or a flow's fields", func(t *testing.T) {
			sb := example()
			sb.Scenes[2].Note = "n"
			sb.Scenes[2].Steps = []storyboard.Step{{Say: "x"}}

			got := problems(t, sb)
			require.Len(t, got, 2)
			assert.Equal(t, "scenes[2].note", got[0].Path)
			assert.Equal(t, "a points scene has no note", got[0].Message)
			assert.Equal(t, "scenes[2].steps", got[1].Path)
		})

		t.Run("a flow may not hold items or a note", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Items = []string{"x"}
				s.Note = "n"
			})

			got := problems(t, sb)
			require.Len(t, got, 2)
			assert.Equal(t, "scenes[1].note", got[0].Path)
			assert.Equal(t, "scenes[1].items", got[1].Path)
			assert.Equal(t, "a flow scene has no items", got[1].Message)
		})
	})

	t.Run("points", func(t *testing.T) {
		t.Run("a points scene without items is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[2].Items = nil

			onlyProblem(t, sb, "scenes[2].items", "a points scene needs 1 to 5 items; this one has 0")
		})

		t.Run("more items than the limit are rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[2].Items = []string{"a", "b", "c", "d", "e", "f"}

			onlyProblem(t, sb, "scenes[2].items", "a points scene needs 1 to 5 items; this one has 6")
		})

		t.Run("a blank item is rejected by its position", func(t *testing.T) {
			sb := example()
			sb.Scenes[2].Items[1] = " "

			onlyProblem(t, sb, "scenes[2].items[1]", "item 2 is blank")
		})

		t.Run("an item longer than the limit is rejected", func(t *testing.T) {
			sb := example()
			sb.Scenes[2].Items[0] = strings.Repeat("i", storyboard.MaxItem+1)

			onlyProblem(t, sb, "scenes[2].items[0]", `the item "`+strings.Repeat("i", 40)+`…" is 91 characters; the limit is 90`)
		})
	})

	t.Run("lanes and nodes", func(t *testing.T) {
		t.Run("a flow without lanes is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes = nil
				s.Groups = nil
				s.Edges = nil
				s.Steps = nil
			})

			got := problems(t, sb)
			require.Len(t, got, 2)
			assert.Equal(t, "scenes[1].lanes", got[0].Path)
			assert.Equal(t, "a flow needs 1 to 3 lanes; this one has 0", got[0].Message)
		})

		t.Run("more lanes than the limit are rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes = append(s.Lanes,
					storyboard.Lane{Nodes: []storyboard.Node{node("a", "A")}},
					storyboard.Lane{Nodes: []storyboard.Node{node("b", "B")}},
				)
				s.Steps = append(s.Steps, storyboard.Step{Focus: []storyboard.Chain{{"a"}, {"b"}}, Say: "More."})
			})

			onlyProblem(t, sb, "scenes[1].lanes", "a flow needs 1 to 3 lanes; this one has 4")
		})

		t.Run("an empty lane is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes = append(s.Lanes, storyboard.Lane{})
			})

			onlyProblem(t, sb, "scenes[1].lanes[2]", "lane 3 needs 1 to 6 nodes; it has 0")
		})

		t.Run("a lane with more nodes than the limit is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				for _, id := range []string{"n1", "n2", "n3", "n4"} {
					s.Lanes[0].Nodes = append(s.Lanes[0].Nodes, node(id, id))
				}
				s.Steps = append(s.Steps, storyboard.Step{Focus: []storyboard.Chain{{"n1"}, {"n2"}, {"n3"}, {"n4"}}, Say: "More."})
			})

			onlyProblem(t, sb, "scenes[1].lanes[0]", "lane 1 needs 1 to 6 nodes; it has 7")
		})

		t.Run("a node id that starts with a capital is rejected by position", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes[0].Nodes[2].ID = "Pay"
				s.Edges = []storyboard.Chain{{"cart", "checkout"}, {"orders", "stock", "ship"}}
				s.Steps = []storyboard.Step{
					{Focus: []storyboard.Chain{{"cart", "checkout"}, {"orders", "stock", "ship"}}, Say: "Everything."},
				}
			})

			onlyProblem(t, sb, "scenes[1].lanes[0][2]",
				`the node id "Pay" is not usable; start with a lowercase letter and use only lowercase letters, digits, "-" and "_"`)
		})

		t.Run("ids with a digit, dash or underscore after the first letter are accepted", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes[0].Nodes[0].ID = "a1-b_c"
				s.Edges[0] = storyboard.Chain{"a1-b_c", "checkout", "payment"}
				s.Steps[0].Focus = []storyboard.Chain{{"a1-b_c", "checkout"}}
			})

			assert.NoError(t, sb.Validate())
		})

		t.Run("a blank id and an id starting with a digit are rejected", func(t *testing.T) {
			for _, id := range []string{"", "1a", "-a", "a b"} {
				sb := flowOf(func(s *storyboard.Scene) {
					s.Lanes[0].Nodes[0].ID = id
					s.Edges = []storyboard.Chain{{"checkout", "payment"}, {"payment", "orders"}, {"orders", "stock", "ship"}}
					s.Steps = []storyboard.Step{{Focus: []storyboard.Chain{{"checkout", "payment"}, {"orders", "stock", "ship"}}, Say: "x"}}
				})

				got := problems(t, sb)
				require.NotEmpty(t, got, id)
				assert.Equal(t, "scenes[1].lanes[0][0]", got[0].Path, id)
			}
		})

		t.Run("an id with a capital after the first letter is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes[0].Nodes[0].ID = "cArt"
				s.Edges = []storyboard.Chain{{"checkout", "payment"}, {"payment", "orders"}, {"orders", "stock", "ship"}}
				s.Steps = []storyboard.Step{{Focus: []storyboard.Chain{{"checkout", "payment"}, {"orders", "stock", "ship"}}, Say: "x"}}
			})

			got := problems(t, sb)
			assert.Equal(t, "scenes[1].lanes[0][0]", got[0].Path)
		})

		t.Run("a node id used twice is rejected at its second use", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes[1].Nodes[0].ID = "cart"
				s.Edges = []storyboard.Chain{{"cart", "checkout", "payment"}, {"stock", "ship"}}
				s.Steps = []storyboard.Step{{Focus: []storyboard.Chain{{"cart", "checkout", "payment"}, {"stock", "ship"}}, Say: "x"}}
			})

			onlyProblem(t, sb, "scenes[1].lanes[1][0]", `the node id "cart" is used twice in this flow`)
		})

		t.Run("a node without a label is rejected by its id", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Lanes[0].Nodes[1].Label = " " })

			onlyProblem(t, sb, "scenes[1].lanes[0].checkout", `the node "checkout" needs a label`)
		})

		t.Run("a label longer than the limit is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Lanes[1].Nodes[2].Label = strings.Repeat("l", storyboard.MaxLabel+1) })

			onlyProblem(t, sb, "scenes[1].lanes[1].ship",
				`the node label "`+strings.Repeat("l", 25)+`" is 25 characters; the limit is 24`)
		})
	})

	t.Run("edges", func(t *testing.T) {
		t.Run("a chain of one id is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `the edge "cart" needs at least two nodes joined by ">", as in "a>b"`)
		})

		t.Run("an empty chain is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{}) })

			got := problems(t, sb)
			require.Len(t, got, 1)
			assert.Equal(t, "scenes[1].edges[3]", got[0].Path)
		})

		t.Run("a blank id inside a chain is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "", "payment"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `the chain "cart>>payment" has an empty id`)
		})

		t.Run("an unknown id is named", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "zzzzzz"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `no node is called "zzzzzz"`)
		})

		t.Run("an unknown id within edit distance two gets a suggestion", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "chekout"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `no node is called "chekout" (did you mean "checkout"?)`)
		})

		t.Run("an unknown id three edits away gets no suggestion", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "cxxxkout"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `no node is called "cxxxkout"`)
		})

		t.Run("an edge from a node to itself is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "cart"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `the edge "cart>cart" joins a node to itself`)
		})

		t.Run("an edge declared twice is rejected at the second declaration", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "checkout"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]", `the edge "cart>checkout" is declared twice`)
		})

		t.Run("the same two nodes in the opposite direction are rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"checkout", "cart"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]",
				`the edge "checkout>cart" runs against "cart>checkout"; only one direction can be drawn between two nodes`)
		})

		t.Run("a chain may be written against the order of its lane", func(t *testing.T) {
			sb := storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{{
				Kind:    storyboard.Flow,
				Heading: "f",
				Lanes:   []storyboard.Lane{{Nodes: []storyboard.Node{node("a", "A"), node("b", "B"), node("c", "C")}}},
				Edges:   []storyboard.Chain{{"c", "b", "a"}},
				Steps:   []storyboard.Step{{Focus: []storyboard.Chain{{"c", "b", "a"}}, Say: "s"}},
			}}}

			assert.NoError(t, sb.Validate())
		})

		t.Run("an edge that skips a node in its lane is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "payment"}) })

			onlyProblem(t, sb, "scenes[1].edges[3]",
				`the edge "cart>payment" skips a node; an edge joins neighbouring nodes in a lane`)
		})

		t.Run("an edge that skips a lane is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Lanes = append(s.Lanes, storyboard.Lane{Nodes: []storyboard.Node{node("log", "Log")}})
				s.Edges = append(s.Edges, storyboard.Chain{"cart", "log"})
				s.Steps = append(s.Steps, storyboard.Step{Focus: []storyboard.Chain{{"log"}}, Say: "Logged."})
			})

			onlyProblem(t, sb, "scenes[1].edges[3]",
				`the edge "cart>log" skips a lane; an edge joins nodes in adjacent lanes`)
		})

		t.Run("an edge between adjacent lanes may join nodes in different columns", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Edges = append(s.Edges, storyboard.Chain{"cart", "ship"}) })

			assert.NoError(t, sb.Validate())
		})

		t.Run("many problems on one chain keep the order of the pairs", func(t *testing.T) {
			cycle := []string{"a", "c", "b"}
			chain := storyboard.Chain{}
			for i := 0; i < 20; i++ {
				chain = append(chain, cycle[i%3])
			}
			sb := storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{{
				Kind:    storyboard.Flow,
				Heading: "f",
				Lanes:   []storyboard.Lane{{Nodes: []storyboard.Node{node("a", "A"), node("b", "B"), node("c", "C")}}},
				Edges:   []storyboard.Chain{chain},
				Steps:   []storyboard.Step{{Focus: []storyboard.Chain{{"a"}, {"b"}, {"c"}}, Say: "s"}},
			}}}

			got := problems(t, sb)

			require.Len(t, got, 17)
			assert.Equal(t, `the edge "a>c" skips a node; an edge joins neighbouring nodes in a lane`, got[0].Message)
			pairs := []string{"a>c", "c>b", "b>a"}
			for i, p := range got[1:] {
				assert.Equal(t, `the edge "`+pairs[(i+3)%3]+`" is declared twice`, p.Message, "problem %d", i+1)
			}
		})

		t.Run("each bad pair of a long chain is reported once", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Edges = append(s.Edges, storyboard.Chain{"cart", "payment", "stock"})
			})

			got := problems(t, sb)
			require.Len(t, got, 1)
			assert.Contains(t, got[0].Message, `"cart>payment"`)
		})
	})

	t.Run("groups", func(t *testing.T) {
		t.Run("more groups than the limit are rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Groups = nil
				for _, id := range []string{"cart", "checkout", "payment", "orders", "stock"} {
					s.Groups = append(s.Groups, storyboard.Group{Label: "G" + id, Nodes: []string{id}})
				}
			})

			onlyProblem(t, sb, "scenes[1].groups", "a flow allows at most 4 groups; this one has 5")
		})

		t.Run("a blank group label is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Label = "" })

			onlyProblem(t, sb, "scenes[1].groups[0].label", "the group needs a label")
		})

		t.Run("a group label longer than the limit is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Label = strings.Repeat("g", storyboard.MaxGroupLabel+1) })

			onlyProblem(t, sb, "scenes[1].groups[0].label",
				`the group label "`+strings.Repeat("g", 29)+`" is 29 characters; the limit is 28`)
		})

		t.Run("a group without nodes is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Nodes = nil })

			onlyProblem(t, sb, "scenes[1].groups[0]", `the group "Fulfilment" needs at least one node`)
		})

		t.Run("a group node that does not exist is rejected with a suggestion", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Nodes = []string{"stock", "shipp"} })

			onlyProblem(t, sb, "scenes[1].groups[0].nodes[1]", `no node is called "shipp" (did you mean "ship"?)`)
		})

		t.Run("a group across two lanes is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Nodes = []string{"payment", "orders"} })

			onlyProblem(t, sb, "scenes[1].groups[0]", `the group "Fulfilment" has nodes in more than one lane`)
		})

		t.Run("a group with a gap is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Nodes = []string{"orders", "ship"} })

			onlyProblem(t, sb, "scenes[1].groups[0]",
				`the group "Fulfilment" skips a node; its nodes must be next to each other`)
		})

		t.Run("a group lists its nodes in any order", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Nodes = []string{"ship", "stock"} })

			assert.NoError(t, sb.Validate())
		})

		t.Run("a node in two groups is rejected at the second", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Groups = append(s.Groups, storyboard.Group{Label: "Billing", Nodes: []string{"payment", "orders"}})
				s.Groups[1].Nodes = []string{"checkout", "payment"}
				s.Groups = append(s.Groups, storyboard.Group{Label: "Late", Nodes: []string{"ship"}})
			})

			onlyProblem(t, sb, "scenes[1].groups[2].nodes[0]", `the node "ship" is already in the group "Fulfilment"`)
		})

		t.Run("a node listed twice in one group is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Groups[0].Nodes = []string{"stock", "stock", "ship"} })

			onlyProblem(t, sb, "scenes[1].groups[0].nodes[1]", `the node "stock" is listed twice in this group`)
		})
	})

	t.Run("steps", func(t *testing.T) {
		t.Run("a flow without steps is rejected and its nodes are not also reported", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps = nil })

			onlyProblem(t, sb, "scenes[1].steps", "a flow needs 1 to 12 steps; this one has 0")
		})

		t.Run("exactly the limit of steps is accepted", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				for len(s.Steps) < storyboard.MaxSteps {
					s.Steps = append(s.Steps, storyboard.Step{Focus: []storyboard.Chain{{"cart"}}, Say: "Again."})
				}
			})

			assert.NoError(t, sb.Validate())
		})

		t.Run("more steps than the limit are rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				for len(s.Steps) < storyboard.MaxSteps+1 {
					s.Steps = append(s.Steps, storyboard.Step{Focus: []storyboard.Chain{{"cart"}}, Say: "Again."})
				}
			})

			onlyProblem(t, sb, "scenes[1].steps", "a flow needs 1 to 12 steps; this one has 13")
		})

		t.Run("a step without a caption is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[2].Say = "" })

			onlyProblem(t, sb, "scenes[1].steps[2].say", "step 3 needs a caption (say)")
		})

		t.Run("a caption longer than the limit is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[0].Say = strings.Repeat("c", storyboard.MaxCaption+1) })

			onlyProblem(t, sb, "scenes[1].steps[0].say",
				`the caption "`+strings.Repeat("c", 40)+`…" is 121 characters; the limit is 120`)
		})

		t.Run("a step without a focus is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[1].Focus = nil })

			got := problems(t, sb)
			assert.Equal(t, "scenes[1].steps[1].focus", got[0].Path)
			assert.Equal(t, "step 2 needs something to focus", got[0].Message)
		})

		t.Run("a focus id that does not exist is rejected with a suggestion", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[0].Focus = []storyboard.Chain{{"cart", "checkot"}} })

			got := problems(t, sb)
			assert.Equal(t, "scenes[1].steps[0].focus[0]", got[0].Path)
			assert.Equal(t, `no node is called "checkot" (did you mean "checkout"?)`, got[0].Message)
		})

		t.Run("a focus chain whose pair is not a declared edge is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[0].Focus = []storyboard.Chain{{"cart", "payment"}} })

			got := problems(t, sb)
			assert.Equal(t, "scenes[1].steps[0].focus[0]", got[0].Path)
			assert.Equal(t, `no edge goes from "cart" to "payment"`, got[0].Message)
		})

		t.Run("a focus chain against the direction of an edge is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[0].Focus = []storyboard.Chain{{"checkout", "cart"}} })

			got := problems(t, sb)
			assert.Equal(t, `no edge goes from "checkout" to "cart"`, got[0].Message)
		})

		t.Run("a focus of a single node needs no edge", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[0].Focus = []storyboard.Chain{{"cart"}, {"checkout"}} })

			assert.NoError(t, sb.Validate())
		})

		t.Run("a negative hold is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[1].Hold = -time.Second })

			onlyProblem(t, sb, "scenes[1].steps[1].hold", "the hold is -1s; it cannot be negative")
		})

		t.Run("a hold above the limit is rejected", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) { s.Steps[1].Hold = 11 * time.Second })

			onlyProblem(t, sb, "scenes[1].steps[1].hold", "the hold is 11s; the limit is 10s")
		})

		t.Run("a hold of zero and of exactly the limit are accepted", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Steps[0].Hold = 0
				s.Steps[1].Hold = storyboard.MaxHold
			})

			assert.NoError(t, sb.Validate())
		})

		t.Run("a node that no step focuses is rejected by its id", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Steps[2].Focus = []storyboard.Chain{{"orders", "stock"}}
			})

			onlyProblem(t, sb, "scenes[1].lanes[1].ship", `the node "ship" is never focused by a step, so it would never appear`)
		})

		t.Run("an edge needs no focus of its own once both nodes appear", func(t *testing.T) {
			sb := flowOf(func(s *storyboard.Scene) {
				s.Steps = []storyboard.Step{
					{Focus: []storyboard.Chain{{"cart"}, {"checkout"}, {"payment"}, {"orders"}, {"stock"}, {"ship"}}, Say: "All."},
				}
			})

			assert.NoError(t, sb.Validate())
		})
	})

	t.Run("several problems", func(t *testing.T) {
		t.Run("five broken rules give five problems in document order", func(t *testing.T) {
			sb := example()
			sb.Video = ""
			sb.Scenes[0].Heading = ""
			sb.Scenes[1].Lanes[0].Nodes[1].Label = ""
			sb.Scenes[1].Steps[0].Say = ""
			sb.Scenes[2].Items[0] = ""

			got := problems(t, sb)

			var paths []string
			for _, p := range got {
				paths = append(paths, p.Path)
			}
			assert.Equal(t, []string{
				"video",
				"scenes[0].title",
				"scenes[1].lanes[0].checkout",
				"scenes[1].steps[0].say",
				"scenes[2].items[0]",
			}, paths)
		})

		t.Run("a second flow is reported with its own scene index", func(t *testing.T) {
			sb := example()
			second := orderFlow()
			second.Steps[0].Say = ""
			sb.Scenes = append(sb.Scenes, second)

			got := problems(t, sb)
			require.Len(t, got, 1)
			assert.Equal(t, "scenes[4].steps[0].say", got[0].Path)
		})

		t.Run("two flows may reuse node ids", func(t *testing.T) {
			sb := example()
			sb.Scenes = append(sb.Scenes, orderFlow())

			assert.NoError(t, sb.Validate())
		})
	})
}

func TestSuggest(t *testing.T) {
	t.Run("the closest candidate within two edits is suggested", func(t *testing.T) {
		got, ok := storyboard.Suggest("embedd", []string{"fetch", "embed", "store"})

		assert.True(t, ok)
		assert.Equal(t, "embed", got)
	})

	t.Run("a tie goes to the earlier candidate", func(t *testing.T) {
		got, ok := storyboard.Suggest("ab", []string{"ax", "ay"})

		assert.True(t, ok)
		assert.Equal(t, "ax", got)
	})

	t.Run("nothing within two edits gives no suggestion", func(t *testing.T) {
		_, ok := storyboard.Suggest("embed", []string{"fetch", "store"})

		assert.False(t, ok)
	})

	t.Run("an exact match is not a suggestion", func(t *testing.T) {
		_, ok := storyboard.Suggest("embed", []string{"embed"})

		assert.False(t, ok)
	})

	t.Run("a very long word gives no suggestion and does not take long", func(t *testing.T) {
		_, ok := storyboard.Suggest(strings.Repeat("a", 100000), []string{"a"})

		assert.False(t, ok)
	})
}
