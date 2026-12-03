package query

import "time"

type RenderStill struct {
	Storyboard string
	At         time.Duration
	Width      int
	Height     int
}

type RenderStills struct {
	Storyboard string
	Width      int
	Height     int
}
