package raster_test

import (
	"bytes"
	"image"
	"math"
	"sync"
	"testing"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/video"
	"github.com/pascalallen/reel/internal/reel/infrastructure/raster"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _ video.Rasteriser = (*raster.Rasteriser)(nil)

var canvasSizes = [][2]int{{1920, 1080}, {1280, 720}, {960, 540}, {480, 270}}

func TestRasteriseBackground(t *testing.T) {
	r := newRasteriser(t)

	t.Run("the background colour fills every corner at every size", func(t *testing.T) {
		p := picture.Picture{Background: blue, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(600, 300), Max: pt(1300, 800), Fill: white}),
		}}
		for _, s := range canvasSizes {
			img := render(t, r, p, s[0], s[1])
			for _, c := range [][2]int{{0, 0}, {s[0] - 1, 0}, {0, s[1] - 1}, {s[0] - 1, s[1] - 1}} {
				assert.Equal(t, colourPixel(blue), pixel(img, c[0], c[1]), "%dx%d corner %v", s[0], s[1], c)
			}
		}
	})

	t.Run("the Frame is fully opaque when the background is, whatever is drawn over it", func(t *testing.T) {
		img := render(t, r, goldenPictures()["translucent-overlap"], 960, 540)
		for i := 3; i < len(img.Pix); i += 4 {
			require.Equal(t, uint8(255), img.Pix[i])
		}
		img = render(t, r, composed(), 960, 540)
		for i := 3; i < len(img.Pix); i += 4 {
			require.Equal(t, uint8(255), img.Pix[i])
		}
	})

	t.Run("a previous Frame in the destination is overwritten", func(t *testing.T) {
		dst := solid(480, 270, red)
		require.NoError(t, r.Rasterise(picture.Picture{Background: ink}, dst))
		assert.Equal(t, 0, countDiff(dst, solid(480, 270, ink), 0))
	})
}

func TestRasteriseScale(t *testing.T) {
	r := newRasteriser(t)
	p := picture.Picture{Background: white, Items: []picture.Item{
		rectItem(picture.Rect{Min: pt(480, 270), Max: pt(1440, 810), Fill: black}),
	}}

	t.Run("the logical canvas is scaled uniformly to the destination", func(t *testing.T) {
		for _, s := range canvasSizes {
			img := render(t, r, p, s[0], s[1])
			b, found := inkBounds(img, white, 128)
			require.True(t, found)
			k := float64(s[0]) / 1920
			assert.InDelta(t, 480*k, float64(b.Min.X), 1.01, "%dx%d left", s[0], s[1])
			assert.InDelta(t, 270*k, float64(b.Min.Y), 1.01, "%dx%d top", s[0], s[1])
			assert.InDelta(t, 1440*k, float64(b.Max.X), 1.01, "%dx%d right", s[0], s[1])
			assert.InDelta(t, 810*k, float64(b.Max.Y), 1.01, "%dx%d bottom", s[0], s[1])
		}
	})

	t.Run("a destination within a pixel of 16:9 is accepted", func(t *testing.T) {
		dst := image.NewRGBA(image.Rect(0, 0, 854, 480))
		assert.NoError(t, r.Rasterise(p, dst))
	})
}

func TestRasteriseRect(t *testing.T) {
	r := newRasteriser(t)

	t.Run("a stroke is centred on the edge of the rectangle", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Stroke: black, StrokeWidth: 20}),
		}}
		img := render(t, r, p, 1920, 1080)
		assert.Equal(t, colourPixel(black), pixel(img, 395, 550), "outside half of the stroke")
		assert.Equal(t, colourPixel(black), pixel(img, 405, 550), "inside half of the stroke")
		assert.Equal(t, colourPixel(white), pixel(img, 385, 550), "beyond the stroke")
		assert.Equal(t, colourPixel(white), pixel(img, 415, 550), "an unfilled interior stays background")
		assert.Equal(t, colourPixel(white), pixel(img, 800, 550))
	})

	t.Run("corners are rounded", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Radius: 100, Fill: black}),
		}}
		img := render(t, r, p, 1920, 1080)
		assert.Equal(t, colourPixel(white), pixel(img, 402, 302), "the sharp corner is cut away")
		assert.Equal(t, colourPixel(black), pixel(img, 800, 302), "the straight edge is filled")
		assert.Equal(t, colourPixel(black), pixel(img, 460, 360), "inside the arc")
	})

	t.Run("a dashed stroke alternates ink and gaps along an edge", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Stroke: black, StrokeWidth: 10, Dash: []float64{40, 40}}),
		}}
		solidP := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Stroke: black, StrokeWidth: 10}),
		}}
		dashed := render(t, r, p, 1920, 1080)
		plain := render(t, r, solidP, 1920, 1080)
		transitions := 0
		prev := false
		for x := 450; x < 1150; x++ {
			on := pixel(dashed, x, 300)[0] < 128
			if x > 450 && on != prev {
				transitions++
			}
			prev = on
		}
		assert.GreaterOrEqual(t, transitions, 14)
		assert.Equal(t, colourPixel(black), pixel(plain, 480, 300))
		assert.Less(t, countInk(dashed), countInk(plain)*7/10)
	})

	t.Run("a rectangle given its corners in either order is the same", func(t *testing.T) {
		a := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Radius: 40, Fill: blue, Stroke: black, StrokeWidth: 8}),
		}}
		b := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(1200, 800), Max: pt(400, 300), Radius: 40, Fill: blue, Stroke: black, StrokeWidth: 8}),
		}}
		assert.True(t, bytes.Equal(render(t, r, a, 960, 540).Pix, render(t, r, b, 960, 540).Pix))
	})

	t.Run("a negative radius is the same as no radius", func(t *testing.T) {
		a := picture.Picture{Background: white, Items: []picture.Item{rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Radius: -60, Fill: black})}}
		b := picture.Picture{Background: white, Items: []picture.Item{rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Fill: black})}}
		assert.True(t, bytes.Equal(render(t, r, a, 960, 540).Pix, render(t, r, b, 960, 540).Pix))
	})

	t.Run("a stroke of width zero and a rectangle with no area draw nothing", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Stroke: black, StrokeWidth: 0}),
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(400, 800), Fill: black, Stroke: black, StrokeWidth: 6, Dash: []float64{10, 10}}),
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 300), Fill: black}),
		}}
		assert.Equal(t, 0, countDiff(solid(960, 540, white), render(t, r, p, 960, 540), 0))
	})

	t.Run("translucent fill blends over the background in straight alpha", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Fill: picture.Colour{R: 255, G: 0, B: 0, A: 128}}),
		}}
		img := render(t, r, p, 1920, 1080)
		got := pixel(img, 800, 550)
		assert.InDelta(t, 255, int(got[0]), 2)
		assert.InDelta(t, 127, int(got[1]), 2)
		assert.InDelta(t, 127, int(got[2]), 2)
		assert.Equal(t, uint8(255), got[3])
	})

	t.Run("a translucent fill over a dark background lightens it by the straight alpha", func(t *testing.T) {
		p := picture.Picture{Background: black, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1200, 800), Fill: picture.Colour{R: 200, G: 200, B: 200, A: 100}}),
		}}
		img := render(t, r, p, 1920, 1080)
		got := pixel(img, 800, 550)
		assert.InDelta(t, 78, int(got[0]), 2)
	})

	t.Run("two translucent rectangles accumulate where they overlap", func(t *testing.T) {
		half := picture.Colour{R: 0, G: 0, B: 0, A: 128}
		p := picture.Picture{Background: white, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 300), Max: pt(1000, 800), Fill: half}),
			rectItem(picture.Rect{Min: pt(800, 300), Max: pt(1400, 800), Fill: half}),
		}}
		img := render(t, r, p, 1920, 1080)
		single := pixel(img, 500, 550)[0]
		both := pixel(img, 900, 550)[0]
		assert.InDelta(t, 127, int(single), 2)
		assert.InDelta(t, 64, int(both), 2)
	})
}

func TestRasteriseAlphaZero(t *testing.T) {
	r := newRasteriser(t)
	base := picture.Picture{Background: ink, Items: []picture.Item{
		rectItem(picture.Rect{Min: pt(100, 100), Max: pt(500, 300), Fill: blue}),
	}}
	want := render(t, r, base, 960, 540)
	clear := picture.Colour{R: 255, G: 255, B: 255, A: 0}

	cases := map[string]picture.Item{
		"a rectangle": rectItem(picture.Rect{Min: pt(300, 200), Max: pt(900, 700), Radius: 30, Fill: clear, Stroke: clear, StrokeWidth: 10}),
		"text":        textItem(picture.Text{TopLeft: pt(300, 400), Width: 800, Lines: []string{"Order service"}, Font: picture.Sans, Size: 60, LineHeight: 72, Colour: clear}),
		"an arrow":    arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 900), pt(1500, 900)}, Width: 8, Colour: clear, Head: true, Progress: 1}),
	}
	for name, item := range cases {
		t.Run("an item with alpha 0 changes no pixel: "+name, func(t *testing.T) {
			p := picture.Picture{Background: base.Background, Items: append(append([]picture.Item{}, base.Items...), item)}
			got := render(t, r, p, 960, 540)
			assert.True(t, bytes.Equal(want.Pix, got.Pix))
		})
	}
}

func countInk(img *image.RGBA) int {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 128 {
			n++
		}
	}
	return n
}

func TestRasteriseText(t *testing.T) {
	r := newRasteriser(t)

	draw := func(f picture.Font, a picture.Align, size float64, lines ...string) (*image.RGBA, image.Rectangle) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			textItem(picture.Text{TopLeft: pt(300, 400), Width: 1000, Lines: lines, Font: f, Size: size, LineHeight: size * 1.3, Colour: black, Align: a}),
		}}
		img := render(t, r, p, 1920, 1080)
		b, found := inkBounds(img, white, 100)
		require.True(t, found)
		return img, b
	}

	t.Run("text aligned to the end finishes at the right edge of its width", func(t *testing.T) {
		for _, f := range allFonts {
			_, b := draw(f, picture.End, 28, "Order service")
			assert.InDelta(t, 1300, float64(b.Max.X), 2, "font %d", f)
		}
	})

	t.Run("text aligned to the start begins at the left edge of its width", func(t *testing.T) {
		for _, f := range allFonts {
			_, b := draw(f, picture.Start, 48, "Order service")
			assert.InDelta(t, 300, float64(b.Min.X), 4, "font %d", f)
		}
	})

	t.Run("text aligned to the centre is centred in its width", func(t *testing.T) {
		for _, f := range allFonts {
			_, b := draw(f, picture.Centre, 48, "Order service")
			assert.InDelta(t, 800, float64(b.Min.X+b.Max.X)/2, 3, "font %d", f)
		}
	})

	t.Run("the ink width of a string matches its advance within 3 percent", func(t *testing.T) {
		s := "The order service publishes an event"
		for _, f := range allFonts {
			for _, size := range []float64{28, 48, 72} {
				_, b := draw(f, picture.Start, size, s)
				adv := r.Advance(f, size, s)
				assert.InDelta(t, adv, float64(b.Dx()), adv*0.03, "font %d size %v", f, size)
			}
		}
	})

	t.Run("each line sits one line height below the previous one", func(t *testing.T) {
		img, _ := draw(picture.Sans, picture.Start, 48, "HHHH", "HHHH", "HHHH")
		rows := inkRows(img, white, 100)
		var tops []int
		for y := 1; y < len(rows); y++ {
			if rows[y] && !rows[y-1] {
				tops = append(tops, y)
			}
		}
		require.Len(t, tops, 3)
		assert.InDelta(t, 48*1.3, float64(tops[1]-tops[0]), 1.5)
		assert.InDelta(t, 48*1.3, float64(tops[2]-tops[1]), 1.5)
	})

	t.Run("the first line sits inside its line box starting at the top left", func(t *testing.T) {
		for _, f := range allFonts {
			_, b := draw(f, picture.Start, 48, "HHHH")
			assert.GreaterOrEqual(t, b.Min.Y, 400, "font %d", f)
			assert.Less(t, float64(b.Max.Y), 400+48*1.3+1, "font %d", f)
		}
	})

	t.Run("a descender is not clipped", func(t *testing.T) {
		_, withDescender := draw(picture.Sans, picture.Start, 72, "gyp")
		_, without := draw(picture.Sans, picture.Start, 72, "ooo")
		assert.Greater(t, withDescender.Max.Y, without.Max.Y+10)
	})

	t.Run("each Font draws differently", func(t *testing.T) {
		images := make([]*image.RGBA, len(allFonts))
		for i, f := range allFonts {
			images[i], _ = draw(f, picture.Start, 72, "Order service")
		}
		for i := range images {
			for j := i + 1; j < len(images); j++ {
				assert.NotEqual(t, images[i].Pix, images[j].Pix, "fonts %d and %d", i, j)
			}
		}
	})

	t.Run("empty lines and no lines draw nothing", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			textItem(picture.Text{TopLeft: pt(300, 400), Width: 1000, Lines: []string{"", " "}, Font: picture.Sans, Size: 40, LineHeight: 50, Colour: black}),
			textItem(picture.Text{TopLeft: pt(300, 400), Width: 1000, Font: picture.Sans, Size: 40, LineHeight: 50, Colour: black}),
		}}
		img := render(t, r, p, 960, 540)
		assert.Equal(t, 0, countDiff(img, solid(960, 540, white), 0))
	})
}

func TestMeasure(t *testing.T) {
	r := newRasteriser(t)

	t.Run("an advance is positive and grows with the string", func(t *testing.T) {
		for _, f := range allFonts {
			a := r.Advance(f, 40, "order")
			b := r.Advance(f, 40, "order service")
			assert.Greater(t, a, 0.0)
			assert.Greater(t, b, a)
		}
	})

	t.Run("an advance scales linearly with size", func(t *testing.T) {
		for _, f := range allFonts {
			assert.InDelta(t, 2*r.Advance(f, 20, "Order service"), r.Advance(f, 40, "Order service"), 1e-6)
		}
	})

	t.Run("extents are positive and scale linearly with size", func(t *testing.T) {
		for _, f := range allFonts {
			a1, d1 := r.Extents(f, 20)
			a2, d2 := r.Extents(f, 40)
			assert.Greater(t, a1, 0.0)
			assert.Greater(t, d1, 0.0)
			assert.InDelta(t, 2*a1, a2, 1e-9)
			assert.InDelta(t, 2*d1, d2, 1e-9)
		}
	})

	t.Run("kerning narrows a pair that Inter kerns", func(t *testing.T) {
		both := r.Advance(picture.Sans, 100, "AV")
		apart := r.Advance(picture.Sans, 100, "A") + r.Advance(picture.Sans, 100, "V")
		assert.Less(t, both, apart-1)
	})

	t.Run("the monospaced font gives every character one width", func(t *testing.T) {
		assert.InDelta(t, r.Advance(picture.Mono, 50, "iiii"), r.Advance(picture.Mono, 50, "WWWW"), 1e-6)
	})

	t.Run("a size that is not positive and finite measures zero", func(t *testing.T) {
		for _, size := range []float64{0, -10, math.NaN(), math.Inf(1)} {
			assert.Equal(t, 0.0, r.Advance(picture.Sans, size, "abc"), "size %v", size)
			a, d := r.Extents(picture.Sans, size)
			assert.Equal(t, 0.0, a, "size %v", size)
			assert.Equal(t, 0.0, d, "size %v", size)
		}
	})

	t.Run("an empty string and an unknown font measure zero", func(t *testing.T) {
		assert.Equal(t, 0.0, r.Advance(picture.Sans, 40, ""))
		assert.Equal(t, 0.0, r.Advance(picture.Font(99), 40, "abc"))
		a, d := r.Extents(picture.Font(99), 40)
		assert.Equal(t, 0.0, a)
		assert.Equal(t, 0.0, d)
	})

	t.Run("a bold advance is wider than a regular one", func(t *testing.T) {
		assert.Greater(t, r.Advance(picture.SansBold, 60, "Order service"), r.Advance(picture.Sans, 60, "Order service"))
	})
}

func TestRasteriseArrow(t *testing.T) {
	r := newRasteriser(t)
	straight := func(progress float64, head bool) picture.Picture {
		return picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 540), pt(1700, 540)}, Width: 6, Colour: black, Head: head, Progress: progress}),
		}}
	}
	blank := solid(1920, 1080, white)

	t.Run("an arrow at progress 0 changes no pixel", func(t *testing.T) {
		assert.True(t, bytes.Equal(blank.Pix, render(t, r, straight(0, true), 1920, 1080).Pix))
	})

	t.Run("an arrow at progress 0.5 paints about half the pixels of a whole one", func(t *testing.T) {
		half := countInk(render(t, r, straight(0.5, true), 1920, 1080))
		full := countInk(render(t, r, straight(1, true), 1920, 1080))
		ratio := float64(half) / float64(full)
		assert.InDelta(t, 0.5, ratio, 0.05)
	})

	t.Run("an arrow on a bent path stops at its progress along the whole length", func(t *testing.T) {
		p := func(progress float64) picture.Picture {
			return picture.Picture{Background: white, Items: []picture.Item{
				arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 200), pt(1000, 200), pt(1000, 800)}, Width: 6, CornerRadius: 0, Colour: black, Progress: progress}),
			}}
		}
		b, _ := inkBounds(render(t, r, p(0.5), 1920, 1080), white, 128)
		assert.InDelta(t, 200+700+3, float64(b.Max.X), 4, "half of 1400 is still on the first leg of 800")
		assert.InDelta(t, 200+3, float64(b.Max.Y), 4)
		b, _ = inkBounds(render(t, r, p(0.75), 1920, 1080), white, 128)
		assert.InDelta(t, 200+250+3, float64(b.Max.Y), 4, "three quarters of 1400 is 250 past the corner")
		b, _ = inkBounds(render(t, r, p(1), 1920, 1080), white, 128)
		assert.InDelta(t, 800, float64(b.Max.Y), 4)
	})

	t.Run("the arrowhead tip lies at the end of the drawn length", func(t *testing.T) {
		b, _ := inkBounds(render(t, r, straight(1, true), 1920, 1080), white, 128)
		assert.InDelta(t, 1700, float64(b.Max.X), 1.5)
		b, _ = inkBounds(render(t, r, straight(0.5, true), 1920, 1080), white, 128)
		assert.InDelta(t, 200+0.5*1500, float64(b.Max.X), 1.5)
	})

	t.Run("the arrowhead is about 12 long and 10 wide and centred on the line", func(t *testing.T) {
		b, _ := inkBounds(render(t, r, straight(1, true), 1920, 1080), white, 128)
		img := render(t, r, straight(1, true), 1920, 1080)
		col := func(x int) (top, bottom int) {
			top, bottom = -1, -1
			for y := 0; y < 1080; y++ {
				if pixel(img, x, y)[0] < 128 {
					if top < 0 {
						top = y
					}
					bottom = y
				}
			}
			return
		}
		top, bottom := col(b.Max.X - 11)
		assert.InDelta(t, 9, float64(bottom-top+1), 1.5)
		assert.InDelta(t, 540, float64(top+bottom)/2, 1.5)
		top, bottom = col(b.Max.X - 30)
		assert.InDelta(t, 6, float64(bottom-top+1), 1.5)
	})

	t.Run("an arrow without a head ends in a round cap", func(t *testing.T) {
		b, _ := inkBounds(render(t, r, straight(1, false), 1920, 1080), white, 128)
		assert.InDelta(t, 1703, float64(b.Max.X), 1.5)
		assert.InDelta(t, 197, float64(b.Min.X), 1.5)
	})

	t.Run("a corner is rounded by the corner radius", func(t *testing.T) {
		p := func(radius float64) picture.Picture {
			return picture.Picture{Background: white, Items: []picture.Item{
				arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 200), pt(1000, 200), pt(1000, 800)}, Width: 6, CornerRadius: radius, Colour: black, Progress: 1}),
			}}
		}
		sharp := render(t, r, p(0), 1920, 1080)
		round := render(t, r, p(80), 1920, 1080)
		assert.Equal(t, uint8(0), pixel(sharp, 999, 201)[0], "a square corner is inked at the vertex")
		assert.Equal(t, uint8(255), pixel(round, 999, 201)[0], "a rounded corner leaves the vertex clear")
		assert.Equal(t, uint8(0), pixel(round, 1000-80-30, 200)[0], "the leg before the arc is inked")
	})

	t.Run("an oversized corner radius is limited by the legs", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 200), pt(300, 200), pt(300, 300)}, Width: 6, CornerRadius: 5000, Colour: black, Progress: 1}),
		}}
		img := render(t, r, p, 1920, 1080)
		b, found := inkBounds(img, white, 128)
		require.True(t, found)
		assert.GreaterOrEqual(t, b.Min.X, 190)
		assert.LessOrEqual(t, b.Max.X, 310)
	})

	t.Run("progress beyond the range is limited to whole", func(t *testing.T) {
		assert.True(t, bytes.Equal(render(t, r, straight(1, true), 960, 540).Pix, render(t, r, straight(7, true), 960, 540).Pix))
		assert.Equal(t, 0, countDiff(solid(960, 540, white), render(t, r, straight(-3, true), 960, 540), 0))
	})

	t.Run("a translucent arrow is one even tone where its head meets its line", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 540), pt(1700, 540)}, Width: 6, Colour: picture.Colour{A: 128}, Head: true, Progress: 1}),
		}}
		img := render(t, r, p, 1920, 1080)
		for x := 1670; x < 1695; x++ {
			assert.InDelta(t, 127, int(pixel(img, x, 540)[0]), 2, "x=%d", x)
		}
	})

	t.Run("a very short arrow draws a small head that stays within its length", func(t *testing.T) {
		img := render(t, r, straight(0.004, true), 1920, 1080)
		b, found := inkBounds(img, white, 128)
		require.True(t, found)
		assert.GreaterOrEqual(t, b.Min.X, 199)
		assert.InDelta(t, 206, float64(b.Max.X), 1.5)
	})

	t.Run("a shallow bend with a large radius follows the arc", func(t *testing.T) {
		leg := 800.0
		p := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{
				Points:       []picture.Point{pt(200, 300), pt(1000, 300), pt(1000+leg*math.Cos(math.Pi/18), 300+leg*math.Sin(math.Pi/18))},
				Width:        6,
				CornerRadius: 1500,
				Colour:       black,
				Progress:     1,
			}),
		}}
		img := render(t, r, p, 1920, 1080)
		assert.Less(t, pixel(img, 1000, 306)[0], uint8(128), "the arc passes 5.7 px below the corner, a single chord would not")
	})

	t.Run("repeated points draw the same arrow", func(t *testing.T) {
		once := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 200), pt(1000, 200), pt(1000, 800)}, Width: 6, CornerRadius: 60, Colour: black, Head: true, Progress: 1}),
		}}
		twice := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 200), pt(200, 200), pt(1000, 200), pt(1000, 200), pt(1000, 800)}, Width: 6, CornerRadius: 60, Colour: black, Head: true, Progress: 1}),
		}}
		assert.True(t, bytes.Equal(render(t, r, once, 960, 540).Pix, render(t, r, twice, 960, 540).Pix))
	})

	t.Run("an arrow of width zero draws nothing, head included", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 540), pt(1700, 540)}, Width: 0, Colour: black, Head: true, Progress: 1}),
		}}
		assert.Equal(t, 0, countDiff(solid(960, 540, white), render(t, r, p, 960, 540), 0))
	})

	t.Run("an arrow with fewer than two points draws nothing", func(t *testing.T) {
		p := picture.Picture{Background: white, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: []picture.Point{pt(200, 540)}, Width: 6, Colour: black, Head: true, Progress: 1}),
			arrowItem(picture.Arrow{Width: 6, Colour: black, Head: true, Progress: 1}),
		}}
		assert.Equal(t, 0, countDiff(solid(960, 540, white), render(t, r, p, 960, 540), 0))
	})
}

func TestRasteriseErrors(t *testing.T) {
	r := newRasteriser(t)
	p := picture.Picture{Background: ink}

	t.Run("a nil destination is an error", func(t *testing.T) {
		assert.Error(t, r.Rasterise(p, nil))
	})

	t.Run("an empty destination is an error", func(t *testing.T) {
		assert.Error(t, r.Rasterise(p, image.NewRGBA(image.Rect(0, 0, 0, 0))))
	})

	t.Run("a destination that is not 16:9 is an error", func(t *testing.T) {
		assert.Error(t, r.Rasterise(p, image.NewRGBA(image.Rect(0, 0, 100, 100))))
		assert.Error(t, r.Rasterise(p, image.NewRGBA(image.Rect(0, 0, 1920, 1000))))
	})

	t.Run("a destination two pixels away from 16:9 is an error", func(t *testing.T) {
		assert.Error(t, r.Rasterise(p, image.NewRGBA(image.Rect(0, 0, 1920, 1078))))
		assert.Error(t, r.Rasterise(p, image.NewRGBA(image.Rect(0, 0, 1920, 1082))))
	})

	t.Run("a destination that does not start at the origin is an error", func(t *testing.T) {
		assert.Error(t, r.Rasterise(p, image.NewRGBA(image.Rect(10, 10, 490, 280))))
	})

	t.Run("an unknown Font is an error and names the Font", func(t *testing.T) {
		bad := picture.Picture{Background: ink, Items: []picture.Item{
			textItem(picture.Text{TopLeft: pt(10, 10), Width: 100, Lines: []string{"x"}, Font: picture.Font(42), Size: 20, LineHeight: 24, Colour: white}),
		}}
		err := r.Rasterise(bad, image.NewRGBA(image.Rect(0, 0, 480, 270)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "42")
	})

	t.Run("a non-finite coordinate is an error and never a panic", func(t *testing.T) {
		nan := math.NaN()
		cases := map[string]picture.Item{
			"rect":  rectItem(picture.Rect{Min: pt(nan, 0), Max: pt(10, 10), Fill: white}),
			"text":  textItem(picture.Text{TopLeft: pt(0, math.Inf(1)), Width: 10, Lines: []string{"x"}, Size: 20, LineHeight: 24, Colour: white}),
			"arrow": arrowItem(picture.Arrow{Points: []picture.Point{pt(0, 0), pt(nan, 5)}, Width: 2, Colour: white, Progress: 1}),
		}
		for name, item := range cases {
			err := r.Rasterise(picture.Picture{Background: ink, Items: []picture.Item{item}}, image.NewRGBA(image.Rect(0, 0, 480, 270)))
			assert.Error(t, err, name)
		}
	})

	t.Run("a bad Picture leaves the destination untouched", func(t *testing.T) {
		dst := solid(480, 270, red)
		bad := picture.Picture{Background: ink, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(0, 0), Max: pt(10, 10), Fill: white}),
			textItem(picture.Text{TopLeft: pt(10, 10), Width: 100, Lines: []string{"x"}, Font: picture.Font(-1), Size: 20, LineHeight: 24, Colour: white}),
		}}
		require.Error(t, r.Rasterise(bad, dst))
		assert.Equal(t, 0, countDiff(dst, solid(480, 270, red), 0))
	})

	t.Run("a non-finite width, radius or progress is an error", func(t *testing.T) {
		nan := math.NaN()
		for name, a := range map[string]picture.Arrow{
			"width":    {Points: []picture.Point{pt(0, 0), pt(5, 5)}, Width: nan, Colour: white, Progress: 1},
			"radius":   {Points: []picture.Point{pt(0, 0), pt(5, 5)}, Width: 2, CornerRadius: nan, Colour: white, Progress: 1},
			"progress": {Points: []picture.Point{pt(0, 0), pt(5, 5)}, Width: 2, Colour: white, Progress: nan},
		} {
			err := r.Rasterise(picture.Picture{Background: ink, Items: []picture.Item{arrowItem(a)}}, solid(480, 270, ink))
			assert.Error(t, err, name)
		}
	})

	t.Run("a dash length that is not positive is an error", func(t *testing.T) {
		for _, dash := range [][]float64{{0, 10}, {10, -5}} {
			bad := picture.Picture{Background: ink, Items: []picture.Item{
				rectItem(picture.Rect{Min: pt(10, 10), Max: pt(300, 300), Stroke: white, StrokeWidth: 4, Dash: dash}),
			}}
			assert.Error(t, r.Rasterise(bad, solid(480, 270, ink)))
		}
	})

	t.Run("a non-positive text size is an error", func(t *testing.T) {
		bad := picture.Picture{Background: ink, Items: []picture.Item{
			textItem(picture.Text{TopLeft: pt(10, 10), Width: 100, Lines: []string{"x"}, Size: 0, LineHeight: 24, Colour: white}),
		}}
		assert.Error(t, r.Rasterise(bad, image.NewRGBA(image.Rect(0, 0, 480, 270))))
	})

	t.Run("an item with no shape is skipped", func(t *testing.T) {
		dst := image.NewRGBA(image.Rect(0, 0, 480, 270))
		assert.NoError(t, r.Rasterise(picture.Picture{Background: ink, Items: []picture.Item{{}}}, dst))
	})
}

func TestRasteriseDeterminism(t *testing.T) {
	r := newRasteriser(t)
	p := composed()

	t.Run("the same Picture rasterised twice gives identical bytes", func(t *testing.T) {
		a := render(t, r, p, 960, 540)
		b := render(t, r, p, 960, 540)
		assert.True(t, bytes.Equal(a.Pix, b.Pix))
	})

	t.Run("a second Rasteriser gives the same bytes as the first", func(t *testing.T) {
		other := newRasteriser(t)
		assert.True(t, bytes.Equal(render(t, r, p, 960, 540).Pix, render(t, other, p, 960, 540).Pix))
	})

	t.Run("eight goroutines on one Rasteriser give identical bytes", func(t *testing.T) {
		want := render(t, r, p, 960, 540)
		results := make([][]byte, 8)
		advances := make([]float64, 8)
		var wg sync.WaitGroup
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				dst := image.NewRGBA(image.Rect(0, 0, 960, 540))
				if err := r.Rasterise(p, dst); err != nil {
					return
				}
				advances[i] = r.Advance(picture.SansBold, 44, "Order service")
				r.Extents(picture.Mono, 30)
				results[i] = dst.Pix
			}()
		}
		wg.Wait()
		for i := range results {
			assert.True(t, bytes.Equal(want.Pix, results[i]), "goroutine %d", i)
			assert.Equal(t, advances[0], advances[i])
		}
	})
}

func BenchmarkRasteriseComposed1080p(b *testing.B) {
	r := newRasteriser(b)
	p := composed()
	dst := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Rasterise(p, dst); err != nil {
			b.Fatal(err)
		}
	}
}
