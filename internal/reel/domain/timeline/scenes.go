package timeline

import (
	"fmt"
	"math"
	"time"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/domain/theme"
)

const (
	margin       = 96.0
	safeRight    = picture.Width - margin
	safeBottom   = picture.Height - margin
	centreX      = picture.Width / 2
	titleSize    = 72.0
	outroSize    = 64.0
	titleWidth   = 1600.0
	titleCentreY = 500.0
	ruleWidth    = 64.0
	ruleHeight   = 6.0
	headingSize  = 44.0
	headingLH    = 54.0
	noteSize     = 34.0
	noteLH       = 44.0
	noteWidth    = captionWidth
	captionSize  = 34.0
	captionLH    = 44.0
	captionWidth = 1440.0
	captionTop   = safeBottom - 2*captionLH
	areaGap      = 48.0
	itemSize     = 40.0
	itemLH       = 52.0
	itemGap      = 40.0
	itemWidth    = safeRight - margin - itemIndent
	itemIndent   = 40.0
	markerSize   = 14.0
)

func path(i int, rest string) string {
	if rest == "" {
		return fmt.Sprintf("scenes[%d]", i)
	}
	return fmt.Sprintf("scenes[%d].%s", i, rest)
}

func tooLong(i int, field, what string, err *fitError) storyboard.Problem {
	return storyboard.Problem{Path: path(i, field), Message: err.message(what)}
}

func titleScene(sc storyboard.Scene, i int, m picture.Measurer, size float64) (scene, []storyboard.Problem) {
	var problems []storyboard.Problem
	lh := math.Round(size * 1.15)
	heading, err := fit(m, picture.SansBold, size, titleWidth, 2, sc.Heading)
	if err != nil {
		problems = append(problems, tooLong(i, sc.Kind.String(), "heading", err))
	}
	note, err := fit(m, picture.Sans, noteSize, noteWidth, 2, sc.Note)
	if err != nil {
		problems = append(problems, tooLong(i, "note", "note", err))
	}
	if len(problems) > 0 {
		return scene{}, problems
	}
	height := ruleHeight + 32 + float64(len(heading))*lh
	if len(note) > 0 {
		height += 24 + float64(len(note))*noteLH
	}
	top := math.Floor(titleCentreY - height/2)
	s := scene{}
	s.sprites = append(s.sprites, sprite{
		paint: paintAccent,
		rect:  picture.Rect{Min: picture.Point{X: centreX - ruleWidth/2, Y: top}, Max: picture.Point{X: centreX + ruleWidth/2, Y: top + ruleHeight}, Radius: 3},
		looks: steady(1, plain),
	})
	headingTop := top + ruleHeight + 32
	if len(heading) > 0 {
		s.sprites = append(s.sprites, sprite{
			paint: paintText,
			text:  picture.Text{TopLeft: picture.Point{X: centreX - titleWidth/2, Y: headingTop}, Width: titleWidth, Lines: heading, Font: picture.SansBold, Size: size, LineHeight: lh, Align: picture.Centre},
			delay: stagger,
			looks: steady(1, plain),
		})
	}
	if len(note) > 0 {
		s.sprites = append(s.sprites, sprite{
			paint: paintMuted,
			text:  picture.Text{TopLeft: picture.Point{X: centreX - noteWidth/2, Y: headingTop + float64(len(heading))*lh + 24}, Width: noteWidth, Lines: note, Font: picture.Sans, Size: noteSize, LineHeight: noteLH, Align: picture.Centre},
			delay: 2 * stagger,
			looks: steady(1, plain),
		})
	}
	s.time([]time.Duration{reading(sceneMin, sc.Heading, sc.Note)}, nil)
	return s, nil
}

func headingSprite(sc storyboard.Scene, i int, m picture.Measurer, beats int) (*sprite, float64, []storyboard.Problem) {
	lines, err := fit(m, picture.SansSemibold, headingSize, safeRight-margin, 2, sc.Heading)
	if err != nil {
		return nil, margin, []storyboard.Problem{tooLong(i, sc.Kind.String(), "heading", err)}
	}
	if len(lines) == 0 {
		return nil, margin, nil
	}
	return &sprite{
		paint: paintText,
		text:  picture.Text{TopLeft: picture.Point{X: margin, Y: margin}, Width: safeRight - margin, Lines: lines, Font: picture.SansSemibold, Size: headingSize, LineHeight: headingLH, Align: picture.Start},
		looks: steady(beats, plain),
	}, margin + float64(len(lines))*headingLH, nil
}

func pointsScene(sc storyboard.Scene, i int, m picture.Measurer, th theme.Theme) (scene, []storyboard.Problem) {
	beats := max(len(sc.Items), 1)
	heading, bottom, problems := headingSprite(sc, i, m, beats)
	items := make([][]string, len(sc.Items))
	widestLine := 0.0
	for j, it := range sc.Items {
		lines, err := fill(m, picture.Sans, itemSize, itemWidth, 2, it)
		if err != nil {
			problems = append(problems, tooLong(i, fmt.Sprintf("items[%d]", j), "item", err))
			continue
		}
		items[j] = lines
		widestLine = max(widestLine, widest(m, picture.Sans, itemSize, lines))
	}
	if len(problems) > 0 {
		return scene{}, problems
	}
	areaTop := bottom + areaGap
	block := 0.0
	for j, lines := range items {
		if j > 0 {
			block += itemGap
		}
		block += float64(len(lines)) * itemLH
	}
	if block > safeBottom-areaTop {
		return scene{}, []storyboard.Problem{{Path: path(i, ""), Message: fmt.Sprintf("the %d items do not fit on the screen; use fewer items or shorten them", len(sc.Items))}}
	}
	column := itemIndent + math.Ceil(widestLine)
	x := math.Floor(centreX - column/2)
	y := areaTop + math.Floor((safeBottom-areaTop-block)/2)
	s := scene{stepped: len(sc.Items) > 0}
	if heading != nil {
		s.sprites = append(s.sprites, *heading)
	}
	reads := make([]time.Duration, 0, beats)
	for j, lines := range items {
		looks := make([]look, beats)
		for k := range looks {
			looks[k] = plain
			if k > j {
				looks[k] = look{strength: th.Dim}
			}
		}
		var delay time.Duration
		if j == 0 && heading != nil {
			delay = stagger
		}
		s.sprites = append(s.sprites,
			sprite{
				paint: paintAccent,
				rect:  picture.Rect{Min: picture.Point{X: x, Y: y + (itemLH-markerSize)/2}, Max: picture.Point{X: x + markerSize, Y: y + (itemLH+markerSize)/2}, Radius: 3},
				enter: j, delay: delay, looks: looks,
			},
			sprite{
				paint: paintText,
				text:  picture.Text{TopLeft: picture.Point{X: x + itemIndent, Y: y}, Width: column - itemIndent, Lines: lines, Font: picture.Sans, Size: itemSize, LineHeight: itemLH, Align: picture.Start},
				enter: j, delay: delay, looks: looks,
			},
		)
		y += float64(len(lines))*itemLH + itemGap
		reads = append(reads, reading(stepMin, sc.Items[j]))
	}
	if len(sc.Items) == 0 {
		reads = append(reads, reading(sceneMin, sc.Heading))
	}
	s.time(reads, nil)
	return s, nil
}

func captionText(lines []string) *picture.Text {
	if len(lines) == 0 {
		return nil
	}
	return &picture.Text{
		TopLeft:    picture.Point{X: centreX - captionWidth/2, Y: captionTop + float64(2-len(lines))*captionLH},
		Width:      captionWidth,
		Lines:      lines,
		Font:       picture.Sans,
		Size:       captionSize,
		LineHeight: captionLH,
		Align:      picture.Centre,
	}
}
