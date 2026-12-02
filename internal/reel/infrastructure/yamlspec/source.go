package yamlspec

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const maxBytes = 1 << 20

type Source struct{}

func (Source) Load(ctx context.Context, path string) (storyboard.Storyboard, error) {
	if err := ctx.Err(); err != nil {
		return storyboard.Storyboard{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return storyboard.Storyboard{}, fmt.Errorf("open storyboard: %w", err)
	}
	if !info.Mode().IsRegular() {
		return storyboard.Storyboard{}, fmt.Errorf("open storyboard %s: not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return storyboard.Storyboard{}, fmt.Errorf("open storyboard: %w", err)
	}
	defer f.Close()
	if opened, statErr := f.Stat(); statErr != nil || !opened.Mode().IsRegular() {
		return storyboard.Storyboard{}, fmt.Errorf("open storyboard %s: not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return storyboard.Storyboard{}, fmt.Errorf("read storyboard %s: %w", path, err)
	}
	if len(data) > maxBytes {
		return storyboard.Storyboard{}, single("the file is larger than 1 MiB; a storyboard is a short file", 1, 1)
	}
	return parse(data)
}

func single(message string, line int, column int) error {
	return &storyboard.Invalid{Problems: []storyboard.Problem{{Message: message, Line: line, Column: column}}}
}
