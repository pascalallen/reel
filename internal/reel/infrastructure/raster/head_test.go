package raster

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func turnPaths() map[string][]vec {
	return map[string][]vec{
		"east then south":   {{100, 100}, {400, 100}, {400, 300}},
		"east then north":   {{100, 300}, {400, 300}, {400, 100}},
		"south then west":   {{400, 100}, {400, 300}, {100, 300}},
		"north then east":   {{100, 300}, {100, 100}, {400, 100}},
		"three right turns": {{100, 100}, {400, 100}, {400, 300}, {200, 300}, {200, 200}},
		"three left turns":  {{100, 400}, {400, 400}, {400, 100}, {200, 100}, {200, 250}},
	}
}

func sweep(t *testing.T, path []vec, radius float64, step float64, check func(progress float64, body []vec, head [3]vec)) {
	t.Helper()
	points := rounded(path, radius)
	total := pathLength(points)
	for d := step; d <= total+1e-9; d += step {
		drawn := truncate(points, d)
		require.GreaterOrEqual(t, len(drawn), 2)
		body, head := arrowHead(drawn)
		check(d, body, head)
	}
}

func heading(head [3]vec) float64 {
	base := head[1].add(head[2]).scale(0.5)
	d := head[0].sub(base)
	return math.Atan2(d.y, d.x)
}

func wrap(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func TestArrowHeadGeometry(t *testing.T) {
	for name, path := range turnPaths() {
		for _, radius := range []float64{0, 12, 40} {
			t.Run(name+": the body meets the middle of the head's base at every progress", func(t *testing.T) {
				sweep(t, path, radius, 0.25, func(d float64, body []vec, head [3]vec) {
					base := head[1].add(head[2]).scale(0.5)
					assert.InDelta(t, 0, body[len(body)-1].sub(base).length(), 1e-6, "radius %v length %v", radius, d)
				})
			})
			t.Run(name+": the head turns smoothly and never against the path", func(t *testing.T) {
				previous := math.NaN()
				sweep(t, path, radius, 0.25, func(d float64, body []vec, head [3]vec) {
					h := heading(head)
					if !math.IsNaN(previous) && radius > 0 {
						assert.Less(t, math.Abs(wrap(h-previous)), 0.35, "radius %v length %v", radius, d)
					}
					previous = h
				})
			})
		}
	}

	t.Run("the head turns only one way through a single corner", func(t *testing.T) {
		for _, name := range []string{"east then south", "east then north", "south then west", "north then east"} {
			path := turnPaths()[name]
			turn := math.Atan2(path[1].sub(path[0]).cross(path[2].sub(path[1])), path[1].sub(path[0]).dot(path[2].sub(path[1])))
			previous := math.NaN()
			sweep(t, path, 12, 0.1, func(d float64, body []vec, head [3]vec) {
				h := heading(head)
				if !math.IsNaN(previous) {
					delta := wrap(h - previous)
					if turn > 0 {
						assert.GreaterOrEqual(t, delta, -1e-9, "%s length %v", name, d)
					} else {
						assert.LessOrEqual(t, delta, 1e-9, "%s length %v", name, d)
					}
				}
				previous = h
			})
		}
	})

	t.Run("a head longer than what is drawn shrinks and has no body", func(t *testing.T) {
		drawn := []vec{{0, 0}, {3, 0}}
		body, head := arrowHead(drawn)
		assert.Len(t, body, 1)
		assert.InDelta(t, 3, head[0].sub(head[1].add(head[2]).scale(0.5)).length(), 1e-9)
		assert.InDelta(t, arrowHeadWidth/2*3/arrowHeadLength, head[1].sub(head[2]).length()/2, 1e-9)
	})

	t.Run("a first segment shorter than the head puts the base on the next segment", func(t *testing.T) {
		drawn := []vec{{0, 0}, {5, 0}, {5, 40}}
		body, head := arrowHead(drawn)
		base := head[1].add(head[2]).scale(0.5)
		assert.InDelta(t, 0, body[len(body)-1].sub(base).length(), 1e-9)
		assert.InDelta(t, 5, base.x, 1e-9)
		assert.InDelta(t, 40-arrowHeadLength, base.y, 1e-9)
	})

	t.Run("a tip exactly on a vertex points along the segment it ends", func(t *testing.T) {
		drawn := []vec{{0, 0}, {100, 0}, {100, 50}}
		_, head := arrowHead(drawn)
		assert.InDelta(t, math.Pi/2, heading(head), 1e-9)
		drawn = []vec{{0, 0}, {100, 0}}
		_, head = arrowHead(drawn)
		assert.InDelta(t, 0, heading(head), 1e-9)
	})

	t.Run("a head on a long path is 18 long and 14 wide", func(t *testing.T) {
		body, head := arrowHead([]vec{{0, 0}, {200, 0}})
		base := head[1].add(head[2]).scale(0.5)
		assert.InDelta(t, 18, head[0].sub(base).length(), 1e-9)
		assert.InDelta(t, 14, head[1].sub(head[2]).length(), 1e-9)
		assert.InDelta(t, 182, body[len(body)-1].x, 1e-9)
	})
}
