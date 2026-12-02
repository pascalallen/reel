package yamlspec

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func FuzzParse(f *testing.F) {
	f.Add([]byte("video: v\nscenes:\n  - outro: bye\n"))
	f.Add([]byte("video: v\nscenes:\n  - flow: f\n    lanes: [[a: A, b: B]]\n    edges: [a>b]\n    steps:\n      - focus: a>b\n        say: s\n        hold: 1s\n"))
	f.Add([]byte("video: &a v\nscenes: *a\n"))
	f.Add([]byte("---\n---\n"))
	f.Add([]byte("scenes: [[[[[[[[[[[[[[[[\n"))
	f.Add([]byte("\t- a\n"))
	f.Add([]byte("video: v\nscenes:\n  - points: p\n    items: [a, b, c, d, e, f]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		sb, err := parse(data)
		if err == nil {
			require.NoError(t, sb.Validate())
		}
	})
}
