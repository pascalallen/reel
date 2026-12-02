package picture

const (
	Width  = 1920.0
	Height = 1080.0
)

type Point struct {
	X float64
	Y float64
}

type Colour struct {
	R uint8
	G uint8
	B uint8
	A uint8
}

func (c Colour) WithOpacity(opacity float64) Colour {
	if opacity <= 0 {
		c.A = 0
		return c
	}
	if opacity >= 1 {
		return c
	}
	c.A = uint8(float64(c.A)*opacity + 0.5)
	return c
}

type Font int

const (
	Sans Font = iota
	SansMedium
	SansSemibold
	SansBold
	Mono
)

type Align int

const (
	Start Align = iota
	Centre
	End
)

type Rect struct {
	Min         Point
	Max         Point
	Radius      float64
	Fill        Colour
	Stroke      Colour
	StrokeWidth float64
	Dash        []float64
}

type Text struct {
	TopLeft    Point
	Width      float64
	Lines      []string
	Font       Font
	Size       float64
	LineHeight float64
	Colour     Colour
	Align      Align
}

type Arrow struct {
	Points       []Point
	Width        float64
	CornerRadius float64
	Colour       Colour
	Head         bool
	Progress     float64
}

type Item struct {
	Rect  *Rect
	Text  *Text
	Arrow *Arrow
}

type Picture struct {
	Background Colour
	Items      []Item
}

type Measurer interface {
	Advance(font Font, size float64, s string) float64
	Extents(font Font, size float64) (ascent float64, descent float64)
}
