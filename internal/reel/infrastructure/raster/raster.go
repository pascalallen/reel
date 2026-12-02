package raster

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

type Rasteriser struct {
	typesetters *typesetters
}

func New() (*Rasteriser, error) {
	pool, err := newTypesetters()
	if err != nil {
		return nil, err
	}
	return &Rasteriser{typesetters: pool}, nil
}

func (r *Rasteriser) Advance(font picture.Font, size float64, s string) float64 {
	if size <= 0 || !finite(size) || s == "" {
		return 0
	}
	t, err := r.typesetters.acquire()
	if err != nil {
		return 0
	}
	defer r.typesetters.release(t)
	face, err := t.face(font, size)
	if err != nil {
		return 0
	}
	return face.TextWidth(s)
}

func (r *Rasteriser) Extents(font picture.Font, size float64) (float64, float64) {
	if size <= 0 || !finite(size) {
		return 0, 0
	}
	t, err := r.typesetters.acquire()
	if err != nil {
		return 0, 0
	}
	defer r.typesetters.release(t)
	face, err := t.face(font, size)
	if err != nil {
		return 0, 0
	}
	m := face.Metrics()
	return m.Ascent, m.Descent
}

func (r *Rasteriser) Rasterise(p picture.Picture, dst *image.RGBA) error {
	if dst == nil {
		return errors.New("destination is nil")
	}
	b := dst.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return errors.New("destination is empty")
	}
	if b.Min != (image.Point{}) {
		return fmt.Errorf("destination must start at the origin, not %v", b.Min)
	}
	if math.Abs(float64(b.Dx())*9/16-float64(b.Dy())) > 1 {
		return fmt.Errorf("destination %dx%d is not 16:9", b.Dx(), b.Dy())
	}
	if err := validate(p); err != nil {
		return err
	}

	t, err := r.typesetters.acquire()
	if err != nil {
		return err
	}
	defer r.typesetters.release(t)

	fill(dst, p.Background)

	scale := float64(b.Dx()) / picture.Width
	canvasner := &painter{
		out:       rasterizer.FromImage(dst, canvas.DPMM(scale), canvas.LinearColorSpace{}),
		typeset:   t,
		scale:     scale,
		flip:      canvas.Matrix{{1, 0, 0}, {0, -1, float64(b.Dy()) / scale}},
		tolerance: canvas.PixelTolerance / scale,
	}
	for _, item := range p.Items {
		switch {
		case item.Rect != nil:
			canvasner.rect(*item.Rect)
		case item.Text != nil:
			if err := canvasner.text(*item.Text); err != nil {
				return err
			}
		case item.Arrow != nil:
			canvasner.arrow(*item.Arrow)
		}
	}
	canvasner.out.Close()
	return nil
}

func validate(p picture.Picture) error {
	for i, item := range p.Items {
		switch {
		case item.Rect != nil:
			r := item.Rect
			if !finite(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, r.Radius, r.StrokeWidth) {
				return fmt.Errorf("items[%d]: rect has a non-finite number", i)
			}
			for _, d := range r.Dash {
				if !finite(d) || d <= 0 {
					return fmt.Errorf("items[%d]: rect dash %v is not a positive length", i, d)
				}
			}
		case item.Text != nil:
			t := item.Text
			if !finite(t.TopLeft.X, t.TopLeft.Y, t.Width, t.Size, t.LineHeight) {
				return fmt.Errorf("items[%d]: text has a non-finite number", i)
			}
			if t.Size <= 0 {
				return fmt.Errorf("items[%d]: text size %v is not positive", i, t.Size)
			}
			if t.Font < picture.Sans || t.Font > picture.Mono {
				return fmt.Errorf("items[%d]: unknown font %d", i, int(t.Font))
			}
		case item.Arrow != nil:
			a := item.Arrow
			if !finite(a.Width, a.CornerRadius, a.Progress) {
				return fmt.Errorf("items[%d]: arrow has a non-finite number", i)
			}
			for _, pt := range a.Points {
				if !finite(pt.X, pt.Y) {
					return fmt.Errorf("items[%d]: arrow has a non-finite point", i)
				}
			}
		}
	}
	return nil
}

func premultiplied(c picture.Colour) color.RGBA {
	a := uint32(c.A)
	return color.RGBA{
		R: uint8((uint32(c.R)*a + 127) / 255),
		G: uint8((uint32(c.G)*a + 127) / 255),
		B: uint8((uint32(c.B)*a + 127) / 255),
		A: c.A,
	}
}

func fill(dst *image.RGBA, c picture.Colour) {
	px := premultiplied(c)
	b := dst.Bounds()
	row := dst.Pix[:b.Dx()*4]
	for i := 0; i < len(row); i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = px.R, px.G, px.B, px.A
	}
	for y := 1; y < b.Dy(); y++ {
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+len(row)], row)
	}
}

type painter struct {
	out       *rasterizer.Rasterizer
	typeset   *typesetter
	scale     float64
	flip      canvas.Matrix
	tolerance float64
}

func (p *painter) fillPath(path *canvas.Path, c picture.Colour) {
	p.out.RenderPath(path, canvas.Style{Fill: canvas.Paint{Color: premultiplied(c)}, FillRule: canvas.NonZero}, p.flip)
}

func (p *painter) strokePath(path *canvas.Path, c picture.Colour, width float64, capper canvas.Capper, joiner canvas.Joiner) {
	p.out.RenderPath(path, canvas.Style{
		Stroke:       canvas.Paint{Color: premultiplied(c)},
		StrokeWidth:  width,
		StrokeCapper: capper,
		StrokeJoiner: joiner,
		FillRule:     canvas.NonZero,
	}, p.flip)
}

func (p *painter) rect(r picture.Rect) {
	minX, maxX := math.Min(r.Min.X, r.Max.X), math.Max(r.Min.X, r.Max.X)
	minY, maxY := math.Min(r.Min.Y, r.Max.Y), math.Max(r.Min.Y, r.Max.Y)
	w, h := maxX-minX, maxY-minY
	shape := canvas.RoundedRectangle(w, h, math.Max(r.Radius, 0)).Transform(canvas.Identity.Translate(minX, minY))
	if r.Fill.A > 0 {
		p.fillPath(shape.Copy(), r.Fill)
	}
	if r.Stroke.A > 0 {
		outline := shape
		if len(r.Dash) > 0 {
			outline = outline.Dash(0, r.Dash...)
		}
		p.strokePath(outline, r.Stroke, r.StrokeWidth, canvas.ButtCap, canvas.MiterJoin)
	}
}

func (p *painter) text(t picture.Text) error {
	if t.Colour.A == 0 {
		return nil
	}
	face, err := p.typeset.face(t.Font, t.Size)
	if err != nil {
		return err
	}
	metrics := face.Metrics()
	for i, line := range t.Lines {
		if line == "" {
			continue
		}
		glyphs, advance := face.ToPath(line)
		x := t.TopLeft.X
		switch t.Align {
		case picture.Centre:
			x += (t.Width - advance) / 2
		case picture.End:
			x += t.Width - advance
		}
		top := t.TopLeft.Y + float64(i)*t.LineHeight
		baseline := top + (t.LineHeight-(metrics.Ascent+metrics.Descent))/2 + metrics.Ascent
		glyphs = glyphs.Transform(canvas.Matrix{{1, 0, x}, {0, -1, baseline}})
		p.fillPath(glyphs, t.Colour)
	}
	return nil
}

func (p *painter) arrow(a picture.Arrow) {
	if a.Colour.A == 0 || a.Width <= 0 {
		return
	}
	points := rounded(polyline(a.Points), a.CornerRadius)
	total := pathLength(points)
	if len(points) < 2 {
		return
	}
	drawn := truncate(points, total*a.Progress)
	if len(drawn) < 2 {
		return
	}
	length := pathLength(drawn)

	var head *canvas.Path
	body := drawn
	if a.Head {
		headLength := math.Min(arrowHeadLength, length)
		last := drawn[len(drawn)-1].sub(drawn[len(drawn)-2]).unit()
		tip := drawn[len(drawn)-1]
		base := tip.sub(last.scale(headLength))
		half := arrowHeadWidth / 2 * headLength / arrowHeadLength
		normal := vec{-last.y, last.x}.scale(half)
		head = &canvas.Path{}
		head.MoveTo(tip.x, tip.y)
		head.LineTo(base.x+normal.x, base.y+normal.y)
		head.LineTo(base.x-normal.x, base.y-normal.y)
		head.Close()
		body = truncate(drawn, length-headLength)
	}

	var line *canvas.Path
	if len(body) >= 2 {
		line = &canvas.Path{}
		line.MoveTo(body[0].x, body[0].y)
		for _, v := range body[1:] {
			line.LineTo(v.x, v.y)
		}
	}

	switch {
	case head == nil:
		p.strokePath(line, a.Colour, a.Width, canvas.RoundCap, canvas.RoundJoin)
	case line == nil:
		p.fillPath(head, a.Colour)
	case a.Colour.A == 255:
		p.strokePath(line, a.Colour, a.Width, canvas.RoundCap, canvas.RoundJoin)
		p.fillPath(head, a.Colour)
	default:
		outline := line.Stroke(a.Width, canvas.RoundCap, canvas.RoundJoin, p.tolerance)
		p.fillPath(outline.Or(head), a.Colour)
	}
}
