package timeline

import (
	"time"
	"unicode/utf8"
)

const (
	fade       = 250 * time.Millisecond
	enterLen   = 400 * time.Millisecond
	focusLen   = 300 * time.Millisecond
	drawLen    = 500 * time.Millisecond
	stagger    = 60 * time.Millisecond
	captionLag = 150 * time.Millisecond
	captionLen = 150 * time.Millisecond
	finalHold  = 2500 * time.Millisecond
	stepMin    = 2 * time.Second
	sceneMin   = 3 * time.Second
	readBase   = 800 * time.Millisecond
	runesPerS  = 14
)

func reading(least time.Duration, texts ...string) time.Duration {
	runes := 0
	for _, s := range texts {
		runes += utf8.RuneCountInString(s)
	}
	d := readBase + time.Duration((runes*1000+runesPerS/2)/runesPerS)*time.Millisecond
	return max(d, least)
}
