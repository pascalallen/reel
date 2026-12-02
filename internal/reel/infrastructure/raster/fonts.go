package raster

import (
	_ "embed"
	"fmt"
	"runtime"
	"sync"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/tdewolff/canvas"
)

//go:embed fonts/Inter-Regular.ttf
var interRegular []byte

//go:embed fonts/Inter-Medium.ttf
var interMedium []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemiBold []byte

//go:embed fonts/Inter-Bold.ttf
var interBold []byte

//go:embed fonts/JetBrainsMono-Regular.ttf
var jetBrainsMonoRegular []byte

var fontData = [...][]byte{
	picture.Sans:         interRegular,
	picture.SansMedium:   interMedium,
	picture.SansSemibold: interSemiBold,
	picture.SansBold:     interBold,
	picture.Mono:         jetBrainsMonoRegular,
}

type typesetter struct {
	fonts [len(fontData)]*canvas.Font
}

func newTypesetter() (*typesetter, error) {
	t := &typesetter{}
	for i, data := range fontData {
		f, err := canvas.LoadFont(data, 0, canvas.FontRegular)
		if err != nil {
			return nil, fmt.Errorf("load embedded font %d: %w", i, err)
		}
		t.fonts[i] = f
	}
	return t, nil
}

func (t *typesetter) face(font picture.Font, size float64) (*canvas.FontFace, error) {
	if font < 0 || int(font) >= len(t.fonts) {
		return nil, fmt.Errorf("unknown font %d", int(font))
	}
	face := t.fonts[font].Face(1, nil)
	face.MmPerEm = size / float64(face.Font.Head.UnitsPerEm)
	return face, nil
}

type typesetters struct {
	free    chan *typesetter
	mu      sync.Mutex
	created int
	limit   int
}

func newTypesetters() (*typesetters, error) {
	limit := runtime.GOMAXPROCS(0)
	if limit < 1 {
		limit = 1
	}
	pool := &typesetters{free: make(chan *typesetter, limit), limit: limit}
	first, err := newTypesetter()
	if err != nil {
		return nil, err
	}
	pool.created = 1
	pool.free <- first
	return pool, nil
}

func (p *typesetters) acquire() (*typesetter, error) {
	select {
	case t := <-p.free:
		return t, nil
	default:
	}
	p.mu.Lock()
	if p.created < p.limit {
		p.created++
		p.mu.Unlock()
		t, err := newTypesetter()
		if err != nil {
			p.mu.Lock()
			p.created--
			p.mu.Unlock()
			return nil, err
		}
		return t, nil
	}
	p.mu.Unlock()
	return <-p.free, nil
}

func (p *typesetters) release(t *typesetter) {
	p.free <- t
}
