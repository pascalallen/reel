package yamlspec

import (
	"strings"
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
	f.Add([]byte("video: x\nscenes:\n  - points: p\n    items:\n      - " + strings.Repeat("a", 300) + ": b: c\n"))
	f.Add([]byte("video: " + strings.Repeat("x", 500) + ": y\nscenes: []\n"))
	f.Add([]byte(strings.Repeat("[", 300)))
	f.Add([]byte(strings.Repeat("{a: ", 300)))
	f.Add([]byte(strings.Repeat("- ", 300) + "x\n"))
	f.Add([]byte("video: x\nscenes:\n  - title: t\n" + strings.Repeat("    nite: n\n", 50)))
	f.Add([]byte("video: x\nscenes:\n  - points: p\n    items: [a, b\n  - outro: \"two\n      lines\"\n  - title: t\n"))
	f.Add([]byte("\ufeffvideo: x: y\n"))
	f.Add([]byte("video: x\r\nscenes:\r\n  - title: t\r\n    note: a: b\r\n"))
	f.Add([]byte("video: x\nscenes:\n  - title: t\n    note: |\n      block\n  - outro: o: p"))
	f.Add([]byte("video: !!str x\n<<: {theme: ink}\nscenes: [{title: \xff\x01}]\n---\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		sb, err := parse(data)
		if err == nil {
			require.NoError(t, sb.Validate())
		}
	})
}
