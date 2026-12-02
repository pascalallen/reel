package raster_test

import (
	"github.com/pascalallen/reel/internal/reel/domain/picture"
)

func pt(x, y float64) picture.Point { return picture.Point{X: x, Y: y} }

func node(x, y, w, h float64, label string, stroke picture.Colour, fill picture.Colour, text picture.Colour) []picture.Item {
	return []picture.Item{
		rectItem(picture.Rect{Min: pt(x, y), Max: pt(x+w, y+h), Radius: 16, Fill: fill, Stroke: stroke, StrokeWidth: 3}),
		textItem(picture.Text{
			TopLeft: pt(x, y+(h-34*1.2)/2), Width: w, Lines: []string{label},
			Font: picture.SansSemibold, Size: 34, LineHeight: 34 * 1.2, Colour: text, Align: picture.Centre,
		}),
	}
}

func composed() picture.Picture {
	dim := picture.Colour{R: 148, G: 163, B: 184, A: 90}
	var items []picture.Item
	items = append(items, textItem(picture.Text{
		TopLeft: pt(96, 80), Width: 1200, Lines: []string{"Placing an order"},
		Font: picture.SansBold, Size: 64, LineHeight: 76, Colour: paper, Align: picture.Start,
	}))
	items = append(items, rectItem(picture.Rect{
		Min: pt(380, 300), Max: pt(1540, 700), Radius: 28, Stroke: slate, StrokeWidth: 3, Dash: []float64{14, 10},
	}))
	items = append(items, textItem(picture.Text{
		TopLeft: pt(412, 316), Width: 600, Lines: []string{"orders context"},
		Font: picture.Mono, Size: 24, LineHeight: 30, Colour: slate, Align: picture.Start,
	}))
	items = append(items, node(120, 440, 260, 96, "Browser", dim, picture.Colour{}, dim)...)
	items = append(items, node(520, 440, 260, 96, "Gateway", blue, picture.Colour{R: 30, G: 58, B: 138, A: 255}, paper)...)
	items = append(items, node(920, 440, 260, 96, "Order service", blue, picture.Colour{R: 30, G: 58, B: 138, A: 255}, paper)...)
	items = append(items, node(1320, 560, 260, 96, "Database", slate, picture.Colour{}, paper)...)
	items = append(items, arrowItem(picture.Arrow{
		Points: []picture.Point{pt(386, 488), pt(514, 488)}, Width: 4, CornerRadius: 0, Colour: dim, Head: true, Progress: 1,
	}))
	items = append(items, arrowItem(picture.Arrow{
		Points: []picture.Point{pt(786, 488), pt(914, 488)}, Width: 4, CornerRadius: 0, Colour: blue, Head: true, Progress: 1,
	}))
	items = append(items, arrowItem(picture.Arrow{
		Points: []picture.Point{pt(1186, 488), pt(1250, 488), pt(1250, 608), pt(1314, 608)}, Width: 4, CornerRadius: 24, Colour: blue, Head: true, Progress: 0.7,
	}))
	items = append(items, textItem(picture.Text{
		TopLeft: pt(96, 880), Width: 1728, Lines: []string{"The gateway forwards the request,", "and the order service stores it."},
		Font: picture.Sans, Size: 44, LineHeight: 58, Colour: paper, Align: picture.Centre,
	}))
	return picture.Picture{Background: ink, Items: items}
}

func goldenPictures() map[string]picture.Picture {
	text := func(f picture.Font, a picture.Align, lines ...string) picture.Picture {
		return picture.Picture{Background: paper, Items: []picture.Item{
			textItem(picture.Text{TopLeft: pt(160, 300), Width: 1600, Lines: lines, Font: f, Size: 110, LineHeight: 150, Colour: ink, Align: a}),
		}}
	}
	arrow := func(progress float64, points ...picture.Point) picture.Picture {
		return picture.Picture{Background: ink, Items: []picture.Item{
			arrowItem(picture.Arrow{Points: points, Width: 10, CornerRadius: 80, Colour: paper, Head: true, Progress: progress}),
		}}
	}
	corners := []picture.Point{pt(200, 200), pt(1000, 200), pt(1000, 800), pt(1700, 800)}
	return map[string]picture.Picture{
		"rect-rounded-stroke": {Background: paper, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 250), Max: pt(1500, 830), Radius: 120, Fill: picture.Colour{R: 191, G: 219, B: 254, A: 255}, Stroke: blue, StrokeWidth: 24}),
		}},
		"rect-dashed": {Background: paper, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(400, 250), Max: pt(1500, 830), Radius: 90, Stroke: slate, StrokeWidth: 12, Dash: []float64{48, 30}}),
		}},
		"font-sans":          text(picture.Sans, picture.Start, "Order service"),
		"font-sans-medium":   text(picture.SansMedium, picture.Start, "Order service"),
		"font-sans-semibold": text(picture.SansSemibold, picture.Start, "Order service"),
		"font-sans-bold":     text(picture.SansBold, picture.Start, "Order service"),
		"font-mono":          text(picture.Mono, picture.Start, "order.placed"),
		"align-start":        text(picture.Sans, picture.Start, "Gateway", "Order service"),
		"align-centre":       text(picture.Sans, picture.Centre, "Gateway", "Order service"),
		"align-end":          text(picture.Sans, picture.End, "Gateway", "Order service"),
		"text-multiline":     text(picture.SansMedium, picture.Start, "Validate the cart,", "charge the card,", "then publish an event."),
		"arrow-straight":     arrow(1, pt(200, 540), pt(1700, 540)),
		"arrow-corners-half": arrow(0.5, corners...),
		"arrow-corners-full": arrow(1, corners...),
		"translucent-overlap": {Background: paper, Items: []picture.Item{
			rectItem(picture.Rect{Min: pt(300, 200), Max: pt(1100, 800), Radius: 60, Fill: picture.Colour{R: 37, G: 99, B: 235, A: 140}, Stroke: picture.Colour{R: 30, G: 58, B: 138, A: 160}, StrokeWidth: 20}),
			rectItem(picture.Rect{Min: pt(800, 280), Max: pt(1620, 880), Radius: 60, Fill: picture.Colour{R: 220, G: 38, B: 38, A: 120}}),
			textItem(picture.Text{TopLeft: pt(300, 460), Width: 1320, Lines: []string{"overlap"}, Font: picture.SansBold, Size: 120, LineHeight: 150, Colour: picture.Colour{R: 15, G: 23, B: 42, A: 200}, Align: picture.Centre}),
		}},
		"flow-step": composed(),
	}
}
