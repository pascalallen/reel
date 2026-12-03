package timeline_test

import (
	"math"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/timeline"
)

const (
	safe   = 96.0
	safeR  = picture.Width - safe
	safeB  = picture.Height - safe
	finale = 2500 * time.Millisecond
)

type fixture struct {
	name string
	sb   storyboard.Storyboard
}

func fixtures() []fixture {
	return []fixture{
		{"search pipeline in ink", searchPipeline(storyboard.Ink)},
		{"search pipeline in paper", searchPipeline(storyboard.Paper)},
		{"order service in ink", orderService(storyboard.Ink)},
		{"order service in paper", orderService(storyboard.Paper)},
		{"busy service in ink", busyService(storyboard.Ink)},
		{"busy service in paper", busyService(storyboard.Paper)},
	}
}

func samples(tl timeline.Timeline) []time.Duration {
	var out []time.Duration
	for t := time.Duration(0); t <= tl.Duration(); t += 100 * time.Millisecond {
		out = append(out, t)
	}
	return append(out, tl.Duration())
}

func nodes(p picture.Picture) []picture.Rect {
	var out []picture.Rect
	for _, it := range p.Items {
		if it.Rect != nil && it.Rect.Dash == nil && it.Rect.Radius == 12 {
			out = append(out, *it.Rect)
		}
	}
	return out
}

func labels(p picture.Picture) []picture.Rect {
	var out []picture.Rect
	for _, it := range p.Items {
		if t := it.Text; t != nil {
			out = append(out, picture.Rect{Min: t.TopLeft, Max: picture.Point{X: t.TopLeft.X + t.Width, Y: t.TopLeft.Y + float64(len(t.Lines))*t.LineHeight}})
		}
	}
	return out
}

func near(p picture.Point, r picture.Rect, d float64) bool {
	return p.X >= r.Min.X-d && p.X <= r.Max.X+d && p.Y >= r.Min.Y-d && p.Y <= r.Max.Y+d
}

func crosses(a, b picture.Point, r picture.Rect) bool {
	lox, hix := math.Min(a.X, b.X), math.Max(a.X, b.X)
	loy, hiy := math.Min(a.Y, b.Y), math.Max(a.Y, b.Y)
	return lox < r.Max.X-0.5 && hix > r.Min.X+0.5 && loy < r.Max.Y-0.5 && hiy > r.Min.Y+0.5
}

func overlap(a, b picture.Rect) bool {
	return a.Min.X < b.Max.X && b.Min.X < a.Max.X && a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y
}

func whole(v float64) bool {
	return v == math.Round(v)
}

func TestPictureProperties(t *testing.T) {
	for _, fx := range fixtures() {
		tl := compile(t, fx.sb)
		times := samples(tl)
		pictures := make([]picture.Picture, len(times))
		for i, at := range times {
			pictures[i] = tl.PictureAt(at)
		}

		t.Run(fx.name+": every text and rect lies inside the safe margin and text fits its box", func(t *testing.T) {
			for i, p := range pictures {
				for _, it := range p.Items {
					if r := it.Rect; r != nil {
						assert.True(t, r.Min.X >= safe && r.Min.Y >= safe && r.Max.X <= safeR && r.Max.Y <= safeB, "rect %+v at %v", *r, times[i])
					}
					if tx := it.Text; tx != nil {
						assert.True(t, tx.TopLeft.X >= safe && tx.TopLeft.Y >= safe, "text %v at %v", tx.Lines, times[i])
						assert.LessOrEqual(t, tx.TopLeft.X+tx.Width, safeR, "text %v at %v", tx.Lines, times[i])
						assert.LessOrEqual(t, tx.TopLeft.Y+float64(len(tx.Lines))*tx.LineHeight, safeB, "text %v at %v", tx.Lines, times[i])
						for _, l := range tx.Lines {
							assert.LessOrEqual(t, measurer{}.Advance(tx.Font, tx.Size, l), tx.Width, "line %q", l)
						}
					}
				}
			}
		})

		t.Run(fx.name+": no arrow passes through a node or a label it does not start or end at", func(t *testing.T) {
			for i, p := range pictures {
				obstacles := append(nodes(p), labels(p)...)
				for _, a := range arrows(p) {
					first, last := a.Points[0], a.Points[len(a.Points)-1]
					for _, r := range obstacles {
						if near(first, r, 1) || near(last, r, 9) {
							continue
						}
						for k := 1; k < len(a.Points); k++ {
							assert.False(t, crosses(a.Points[k-1], a.Points[k], r), "arrow %v crosses %+v at %v", a.Points, r, times[i])
						}
					}
				}
			}
		})

		t.Run(fx.name+": an arrow stops short of the node it points at and runs in straight segments", func(t *testing.T) {
			p := tl.PictureAt(tl.Duration())
			for _, a := range arrows(p) {
				last := a.Points[len(a.Points)-1]
				gap := math.Inf(1)
				for _, r := range nodes(p) {
					dx := math.Max(math.Max(r.Min.X-last.X, last.X-r.Max.X), 0)
					dy := math.Max(math.Max(r.Min.Y-last.Y, last.Y-r.Max.Y), 0)
					gap = math.Min(gap, math.Hypot(dx, dy))
				}
				assert.Equal(t, 8.0, gap, "arrow %v", a.Points)
				for k := 1; k < len(a.Points); k++ {
					assert.True(t, a.Points[k-1].X == a.Points[k].X || a.Points[k-1].Y == a.Points[k].Y, "arrow %v", a.Points)
				}
			}
		})

		t.Run(fx.name+": no two arrows share an attachment point", func(t *testing.T) {
			p := tl.PictureAt(tl.Duration())
			seen := map[picture.Point]bool{}
			for _, a := range arrows(p) {
				for _, end := range []picture.Point{a.Points[0], a.Points[len(a.Points)-1]} {
					assert.False(t, seen[end], "attachment %v", end)
					seen[end] = true
				}
			}
		})

		t.Run(fx.name+": no two nodes overlap", func(t *testing.T) {
			for i, p := range pictures {
				ns := nodes(p)
				for a := range ns {
					for b := a + 1; b < len(ns); b++ {
						assert.False(t, overlap(ns[a], ns[b]), "at %v", times[i])
					}
				}
			}
		})

		t.Run(fx.name+": a caption never exceeds two lines and sits on the caption grid", func(t *testing.T) {
			for _, p := range pictures {
				for _, it := range p.Items {
					if tx := it.Text; tx != nil && tx.TopLeft.Y >= 896 {
						assert.LessOrEqual(t, len(tx.Lines), 2)
						assert.Equal(t, 984.0, tx.TopLeft.Y+float64(len(tx.Lines))*tx.LineHeight)
					}
				}
			}
		})

		t.Run(fx.name+": everything at rest sits on whole pixels", func(t *testing.T) {
			for _, c := range tl.Cues() {
				p := tl.PictureAt(c.End - time.Millisecond)
				for _, it := range p.Items {
					switch {
					case it.Rect != nil:
						assert.True(t, whole(it.Rect.Min.X) && whole(it.Rect.Min.Y) && whole(it.Rect.Max.X) && whole(it.Rect.Max.Y), "%+v", *it.Rect)
					case it.Text != nil:
						assert.True(t, whole(it.Text.TopLeft.X) && whole(it.Text.TopLeft.Y), "%v", it.Text.Lines)
					case it.Arrow != nil:
						for _, pt := range it.Arrow.Points {
							assert.True(t, whole(pt.X) && whole(pt.Y), "%v", it.Arrow.Points)
						}
					}
				}
			}
		})

		t.Run(fx.name+": equal times give equal pictures, also when called concurrently", func(t *testing.T) {
			var wg sync.WaitGroup
			results := make([][]picture.Picture, 8)
			for g := range results {
				wg.Add(1)
				go func() {
					defer wg.Done()
					out := make([]picture.Picture, len(times))
					for i, at := range times {
						out[i] = tl.PictureAt(at)
					}
					results[g] = out
				}()
			}
			wg.Wait()
			for _, r := range results {
				require.Equal(t, pictures, r)
			}
		})

		t.Run(fx.name+": the final two and a half seconds are one still picture", func(t *testing.T) {
			end := tl.PictureAt(tl.Duration())
			assert.NotEmpty(t, end.Items)
			for at := tl.Duration() - finale; at <= tl.Duration(); at += 50 * time.Millisecond {
				require.Equal(t, end, tl.PictureAt(at), "at %v", at)
			}
		})

		t.Run(fx.name+": the duration is the last cue's end plus the final hold", func(t *testing.T) {
			cues := tl.Cues()
			assert.Equal(t, cues[len(cues)-1].End+finale, tl.Duration())
		})
	}
}

func collinearOverlap(a, b, c, d picture.Point) bool {
	switch {
	case a.Y == b.Y && c.Y == d.Y && a.Y == c.Y:
		return math.Min(math.Max(a.X, b.X), math.Max(c.X, d.X)) > math.Max(math.Min(a.X, b.X), math.Min(c.X, d.X))
	case a.X == b.X && c.X == d.X && a.X == c.X:
		return math.Min(math.Max(a.Y, b.Y), math.Max(c.Y, d.Y)) > math.Max(math.Min(a.Y, b.Y), math.Min(c.Y, d.Y))
	}
	return false
}

func TestLayoutProperties(t *testing.T) {
	for _, fx := range fixtures() {
		tl := compile(t, fx.sb)
		p := tl.PictureAt(tl.Duration())

		t.Run(fx.name+": no two arrows run along the same line", func(t *testing.T) {
			as := arrows(p)
			for i := range as {
				for j := i + 1; j < len(as); j++ {
					for k := 1; k < len(as[i].Points); k++ {
						for l := 1; l < len(as[j].Points); l++ {
							assert.False(t, collinearOverlap(as[i].Points[k-1], as[i].Points[k], as[j].Points[l-1], as[j].Points[l]), "%v and %v", as[i].Points, as[j].Points)
						}
					}
				}
			}
		})

		t.Run(fx.name+": no arrowhead touches a group outline", func(t *testing.T) {
			var groups []picture.Rect
			for _, it := range p.Items {
				if it.Rect != nil && it.Rect.Dash != nil {
					groups = append(groups, *it.Rect)
				}
			}
			for _, a := range arrows(p) {
				box := headBox(a)
				for _, g := range groups {
					assert.False(t, onOutline(box, g), "arrow %v has its head on the outline %+v", a.Points, g)
				}
			}
		})

		t.Run(fx.name+": no two pieces of text overlap", func(t *testing.T) {
			ls := labels(p)
			for i := range ls {
				for j := i + 1; j < len(ls); j++ {
					assert.False(t, overlap(ls[i], ls[j]), "%+v and %+v", ls[i], ls[j])
				}
			}
		})
	}
}

func headBox(a picture.Arrow) picture.Rect {
	tip, from := a.Points[len(a.Points)-1], a.Points[len(a.Points)-2]
	d := math.Hypot(tip.X-from.X, tip.Y-from.Y)
	ux, uy := (tip.X-from.X)/d, (tip.Y-from.Y)/d
	bx, by := tip.X-ux*18, tip.Y-uy*18
	nx, ny := -uy*7, ux*7
	xs := []float64{tip.X, bx + nx, bx - nx}
	ys := []float64{tip.Y, by + ny, by - ny}
	return picture.Rect{
		Min: picture.Point{X: math.Min(xs[0], math.Min(xs[1], xs[2])), Y: math.Min(ys[0], math.Min(ys[1], ys[2]))},
		Max: picture.Point{X: math.Max(xs[0], math.Max(xs[1], xs[2])), Y: math.Max(ys[0], math.Max(ys[1], ys[2]))},
	}
}

func onOutline(box, g picture.Rect) bool {
	inner := picture.Rect{
		Min: picture.Point{X: g.Min.X + g.StrokeWidth, Y: g.Min.Y + g.StrokeWidth},
		Max: picture.Point{X: g.Max.X - g.StrokeWidth, Y: g.Max.Y - g.StrokeWidth},
	}
	inside := box.Min.X >= inner.Min.X && box.Max.X <= inner.Max.X && box.Min.Y >= inner.Min.Y && box.Max.Y <= inner.Max.Y
	return overlap(box, g) && !inside
}
