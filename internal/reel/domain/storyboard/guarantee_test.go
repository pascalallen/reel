package storyboard_test

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

func assertGuarantee(t *testing.T, sb storyboard.Storyboard) {
	t.Helper()
	require.NoError(t, sb.Validate())
	for _, scene := range sb.Scenes {
		ids := map[string]bool{}
		for _, lane := range scene.Lanes {
			require.NotEmpty(t, lane.Nodes)
			for _, n := range lane.Nodes {
				require.NotEmpty(t, n.ID)
				ids[n.ID] = true
			}
		}
		chains := append([]storyboard.Chain{}, scene.Edges...)
		for _, g := range scene.Groups {
			require.NotEmpty(t, g.Nodes)
			chains = append(chains, g.Nodes)
		}
		for _, st := range scene.Steps {
			require.NotEmpty(t, st.Focus)
			chains = append(chains, st.Focus...)
		}
		for _, c := range chains {
			require.NotEmpty(t, c)
			for _, id := range c {
				require.True(t, ids[id], "id %q is used but no node has it", id)
			}
		}
	}
}

func TestValidateZeroValues(t *testing.T) {
	cases := map[string]func(sb *storyboard.Storyboard){
		"a nil list of scenes":               func(sb *storyboard.Storyboard) { sb.Scenes = nil },
		"an empty storyboard":                func(sb *storyboard.Storyboard) { *sb = storyboard.Storyboard{} },
		"a scene of zero kind":               func(sb *storyboard.Storyboard) { sb.Scenes[1] = storyboard.Scene{} },
		"a flow with nil lanes":              func(sb *storyboard.Storyboard) { sb.Scenes[1].Lanes = nil },
		"a flow with an empty list of lanes": func(sb *storyboard.Storyboard) { sb.Scenes[1].Lanes = []storyboard.Lane{} },
		"a lane with nil nodes":              func(sb *storyboard.Storyboard) { sb.Scenes[1].Lanes[0].Nodes = nil },
		"a lane with an empty list of nodes": func(sb *storyboard.Storyboard) { sb.Scenes[1].Lanes[0].Nodes = []storyboard.Node{} },
		"a node of zero value":               func(sb *storyboard.Storyboard) { sb.Scenes[1].Lanes[0].Nodes[0] = storyboard.Node{} },
		"a group of zero value":              func(sb *storyboard.Storyboard) { sb.Scenes[1].Groups[0] = storyboard.Group{} },
		"a group with nil nodes":             func(sb *storyboard.Storyboard) { sb.Scenes[1].Groups[0].Nodes = nil },
		"a group with an empty id":           func(sb *storyboard.Storyboard) { sb.Scenes[1].Groups[0].Nodes = []string{""} },
		"an empty chain in edges":            func(sb *storyboard.Storyboard) { sb.Scenes[1].Edges = append(sb.Scenes[1].Edges, storyboard.Chain{}) },
		"a nil chain in edges":               func(sb *storyboard.Storyboard) { sb.Scenes[1].Edges = append(sb.Scenes[1].Edges, nil) },
		"an empty id in an edge":             func(sb *storyboard.Storyboard) { sb.Scenes[1].Edges[0] = storyboard.Chain{"cart", ""} },
		"a step of zero value":               func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0] = storyboard.Step{} },
		"a step with nil focus":              func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0].Focus = nil },
		"a step with an empty focus list":    func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0].Focus = []storyboard.Chain{} },
		"an empty focus chain":               func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0].Focus = []storyboard.Chain{{}} },
		"a nil focus chain":                  func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0].Focus = []storyboard.Chain{nil} },
		"an empty id in a focus chain":       func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0].Focus = []storyboard.Chain{{""}} },
		"a negative hold":                    func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps[0].Hold = -1 },
		"nil steps":                          func(sb *storyboard.Storyboard) { sb.Scenes[1].Steps = nil },
		"nil items":                          func(sb *storyboard.Storyboard) { sb.Scenes[2].Items = nil },
		"an empty list of items":             func(sb *storyboard.Storyboard) { sb.Scenes[2].Items = []string{} },
		"a zero theme":                       func(sb *storyboard.Storyboard) { sb.Theme = "" },
	}
	for name, mutate := range cases {
		t.Run(name+" is a problem and never a panic", func(t *testing.T) {
			sb := example()
			mutate(&sb)

			assert.NotPanics(t, func() { assert.Error(t, sb.Validate()) })
		})
	}
}

func TestValidateGuarantee(t *testing.T) {
	t.Run("whatever random damage a valid storyboard takes, nil from Validate means every list and id is usable", func(t *testing.T) {
		rng := rand.New(rand.NewSource(7))
		accepted := 0
		for i := 0; i < 20000; i++ {
			sb := example()
			sb.Scenes = append(sb.Scenes, orderFlow())
			for d := 0; d < 1+rng.Intn(3); d++ {
				damage(rng, &sb)
			}
			if sb.Validate() == nil {
				accepted++
				assertGuarantee(t, sb)
			}
		}
		assert.Greater(t, accepted, 100)
	})
}

func damage(rng *rand.Rand, sb *storyboard.Storyboard) {
	flow := &sb.Scenes[1]
	if rng.Intn(2) == 0 {
		flow = &sb.Scenes[len(sb.Scenes)-1]
	}
	if len(flow.Lanes) == 0 || len(flow.Steps) == 0 {
		return
	}
	ids := []string{"cart", "checkout", "payment", "orders", "stock", "ship", "", "nope"}
	pick := func() string { return ids[rng.Intn(len(ids))] }
	switch rng.Intn(16) {
	case 0:
		flow.Lanes = flow.Lanes[:rng.Intn(len(flow.Lanes)+1)]
	case 1:
		l := rng.Intn(len(flow.Lanes))
		flow.Lanes[l].Nodes = flow.Lanes[l].Nodes[:rng.Intn(len(flow.Lanes[l].Nodes)+1)]
	case 2:
		flow.Edges = append(flow.Edges, storyboard.Chain{pick(), pick()})
	case 3:
		flow.Edges = append(flow.Edges, storyboard.Chain{pick()})
	case 4:
		flow.Edges = append(flow.Edges, storyboard.Chain{})
	case 5:
		if len(flow.Edges) > 0 {
			flow.Edges = flow.Edges[:rng.Intn(len(flow.Edges))]
		}
	case 6:
		s := rng.Intn(len(flow.Steps))
		flow.Steps[s].Focus = append(flow.Steps[s].Focus, storyboard.Chain{pick()})
	case 7:
		s := rng.Intn(len(flow.Steps))
		flow.Steps[s].Focus = append(flow.Steps[s].Focus, storyboard.Chain{})
	case 8:
		s := rng.Intn(len(flow.Steps))
		flow.Steps[s].Focus = nil
	case 9:
		flow.Steps = flow.Steps[:rng.Intn(len(flow.Steps)+1)]
	case 10:
		flow.Groups = append(flow.Groups, storyboard.Group{Label: "G", Nodes: []string{pick(), pick()}})
	case 11:
		flow.Groups = append(flow.Groups, storyboard.Group{Label: "G"})
	case 12:
		l := rng.Intn(len(flow.Lanes))
		if len(flow.Lanes[l].Nodes) > 0 {
			flow.Lanes[l].Nodes[rng.Intn(len(flow.Lanes[l].Nodes))].ID = pick()
		}
	case 13:
		flow.Lanes = append(flow.Lanes, storyboard.Lane{})
	case 14:
		flow.Edges = append(flow.Edges, storyboard.Chain{pick(), pick(), pick()})
	case 15:
		s := rng.Intn(len(flow.Steps))
		flow.Steps[s].Focus = append(flow.Steps[s].Focus, storyboard.Chain{pick(), pick()})
	}
}

func within(t *testing.T, name string, sb storyboard.Storyboard) {
	t.Helper()
	start := time.Now()
	var err error
	assert.NotPanics(t, func() { err = sb.Validate() })
	assert.Less(t, time.Since(start), time.Duration(slowdown)*time.Second, name)
	var invalid *storyboard.Invalid
	require.ErrorAs(t, err, &invalid, name)
	assert.LessOrEqual(t, len(invalid.Problems), 8, "%s: an oversized list is reported once, not walked: %v", name, invalid.Problems)
}

func bombFlow() storyboard.Scene {
	return storyboard.Scene{Kind: storyboard.Flow, Heading: "f", Lanes: []storyboard.Lane{{Nodes: []storyboard.Node{node("a", "A"), node("b", "B")}}}}
}

func TestValidateStaysFastOnOversizedInput(t *testing.T) {
	const n = 40000
	t.Run("a lane of forty thousand nodes with as many unknown edges", func(t *testing.T) {
		scene := bombFlow()
		for i := 0; i < n; i++ {
			scene.Lanes[0].Nodes = append(scene.Lanes[0].Nodes, node("n"+strconv.Itoa(i), ""))
			scene.Edges = append(scene.Edges, storyboard.Chain{"x" + strconv.Itoa(i), "y" + strconv.Itoa(i)})
		}
		within(t, "nodes", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("forty thousand edges naming unknown ids in a small flow", func(t *testing.T) {
		scene := bombFlow()
		for i := 0; i < n; i++ {
			scene.Edges = append(scene.Edges, storyboard.Chain{"a", "ab" + strconv.Itoa(i%7)})
		}
		within(t, "edges", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("forty thousand lanes", func(t *testing.T) {
		scene := bombFlow()
		for i := 0; i < n; i++ {
			scene.Lanes = append(scene.Lanes, storyboard.Lane{Nodes: []storyboard.Node{node("l"+strconv.Itoa(i), "L")}})
		}
		scene.Steps = []storyboard.Step{{Focus: []storyboard.Chain{{"a"}}, Say: "s"}}
		within(t, "lanes", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("forty thousand steps each with unknown focus", func(t *testing.T) {
		scene := bombFlow()
		for i := 0; i < n; i++ {
			scene.Steps = append(scene.Steps, storyboard.Step{Focus: []storyboard.Chain{{"zz" + strconv.Itoa(i)}}, Say: "s"})
		}
		within(t, "steps", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("one step with forty thousand focus chains", func(t *testing.T) {
		scene := bombFlow()
		step := storyboard.Step{Say: "s"}
		for i := 0; i < n; i++ {
			step.Focus = append(step.Focus, storyboard.Chain{"zz" + strconv.Itoa(i)})
		}
		scene.Steps = []storyboard.Step{step}
		within(t, "focus chains", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("a focus chain and an edge chain of forty thousand ids", func(t *testing.T) {
		scene := bombFlow()
		long := storyboard.Chain{}
		for i := 0; i < n; i++ {
			long = append(long, "q"+strconv.Itoa(i))
		}
		scene.Edges = []storyboard.Chain{long}
		scene.Steps = []storyboard.Step{{Focus: []storyboard.Chain{long}, Say: "s"}}
		within(t, "long chains", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("forty thousand groups, each naming unknown nodes, and a group of forty thousand ids", func(t *testing.T) {
		scene := bombFlow()
		for i := 0; i < n; i++ {
			scene.Groups = append(scene.Groups, storyboard.Group{Label: "G", Nodes: []string{"zz" + strconv.Itoa(i)}})
		}
		within(t, "groups", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})

		scene = bombFlow()
		g := storyboard.Group{Label: "G"}
		for i := 0; i < n; i++ {
			g.Nodes = append(g.Nodes, "zz"+strconv.Itoa(i))
		}
		scene.Groups = []storyboard.Group{g}
		within(t, "one group", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("forty thousand items and forty thousand scenes", func(t *testing.T) {
		points := storyboard.Scene{Kind: storyboard.Points, Heading: "p"}
		for i := 0; i < n; i++ {
			points.Items = append(points.Items, "")
		}
		within(t, "items", storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{points}})

		sb := storyboard.Storyboard{Video: "v", Theme: storyboard.Ink}
		for i := 0; i < n; i++ {
			sb.Scenes = append(sb.Scenes, storyboard.Scene{Kind: storyboard.Outro})
		}
		within(t, "scenes", sb)
	})

	t.Run("one id and one chain string of a mebibyte", func(t *testing.T) {
		scene := bombFlow()
		huge := strings.Repeat("a", 1<<20)
		scene.Edges = []storyboard.Chain{{"a", huge}}
		scene.Steps = []storyboard.Step{{Focus: []storyboard.Chain{{huge, "a"}}, Say: huge}}
		scene.Lanes[0].Nodes = append(scene.Lanes[0].Nodes, node(huge, huge))
		within(t, "huge strings", storyboard.Storyboard{Video: huge, Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
	})

	t.Run("the edge limit is exact", func(t *testing.T) {
		scene := orderFlow()
		scene.Edges = nil
		for i := 0; i < 87; i++ {
			scene.Edges = append(scene.Edges, storyboard.Chain{"cart", "checkout"})
		}
		got := problems(t, storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
		assert.NotEqual(t, "scenes[0].edges", got[0].Path)

		scene.Edges = append(scene.Edges, storyboard.Chain{"cart", "checkout"})
		got = problems(t, storyboard.Storyboard{Video: "v", Theme: storyboard.Ink, Scenes: []storyboard.Scene{scene}})
		require.Len(t, got, 1)
		assert.Equal(t, "scenes[0].edges", got[0].Path)
		assert.Equal(t, "a flow of 3 lanes of 6 nodes has at most 87 edges; this one has 88", got[0].Message)
	})
}
