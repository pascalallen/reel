package raster_test

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/infrastructure/raster"
	"github.com/stretchr/testify/require"
)

var (
	white = picture.Colour{R: 255, G: 255, B: 255, A: 255}
	black = picture.Colour{R: 0, G: 0, B: 0, A: 255}
	ink   = picture.Colour{R: 15, G: 23, B: 42, A: 255}
	paper = picture.Colour{R: 248, G: 250, B: 252, A: 255}
	blue  = picture.Colour{R: 37, G: 99, B: 235, A: 255}
	slate = picture.Colour{R: 100, G: 116, B: 139, A: 255}
	red   = picture.Colour{R: 220, G: 38, B: 38, A: 255}
)

var allFonts = []picture.Font{picture.Sans, picture.SansMedium, picture.SansSemibold, picture.SansBold, picture.Mono}

func newRasteriser(t testing.TB) *raster.Rasteriser {
	t.Helper()
	r, err := raster.New()
	require.NoError(t, err)
	return r
}

func render(t testing.TB, r *raster.Rasteriser, p picture.Picture, w, h int) *image.RGBA {
	t.Helper()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	require.NoError(t, r.Rasterise(p, dst))
	return dst
}

func pixel(img *image.RGBA, x, y int) [4]uint8 {
	o := img.PixOffset(x, y)
	return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
}

func colourPixel(c picture.Colour) [4]uint8 {
	return [4]uint8{c.R, c.G, c.B, c.A}
}

func differs(a, b [4]uint8, tolerance int) bool {
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d < 0 {
			d = -d
		}
		if d > tolerance {
			return true
		}
	}
	return false
}

func countDiff(a, b *image.RGBA, tolerance int) int {
	n := 0
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if differs(pixel(a, x, y), pixel(b, x, y), tolerance) {
				n++
			}
		}
	}
	return n
}

func inkBounds(img *image.RGBA, background picture.Colour, threshold int) (image.Rectangle, bool) {
	bg := colourPixel(background)
	found := false
	var out image.Rectangle
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if !differs(pixel(img, x, y), bg, threshold) {
				continue
			}
			p := image.Rect(x, y, x+1, y+1)
			if !found {
				out = p
				found = true
			} else {
				out = out.Union(p)
			}
		}
	}
	return out, found
}

func inkRows(img *image.RGBA, background picture.Colour, threshold int) []bool {
	bg := colourPixel(background)
	bounds := img.Bounds()
	rows := make([]bool, bounds.Dy())
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if differs(pixel(img, x, y), bg, threshold) {
				rows[y-bounds.Min.Y] = true
				break
			}
		}
	}
	return rows
}

func solid(w, h int, c picture.Colour) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func rectItem(r picture.Rect) picture.Item {
	return picture.Item{Rect: &r}
}

func textItem(t picture.Text) picture.Item {
	return picture.Item{Text: &t}
}

func arrowItem(a picture.Arrow) picture.Item {
	return picture.Item{Arrow: &a}
}

func writePNG(t testing.TB, path string, img image.Image) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	f, err := os.Create(path)
	require.NoError(t, err)
	defer f.Close()
	require.NoError(t, png.Encode(f, img))
}

func readPNG(t testing.TB, path string) (*image.RGBA, bool) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	require.NoError(t, err)
	out := image.NewRGBA(decoded.Bounds())
	for y := decoded.Bounds().Min.Y; y < decoded.Bounds().Max.Y; y++ {
		for x := decoded.Bounds().Min.X; x < decoded.Bounds().Max.X; x++ {
			out.Set(x, y, decoded.At(x, y))
		}
	}
	return out, true
}
