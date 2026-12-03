package yamlspec_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
	"github.com/pascalallen/reel/internal/reel/infrastructure/yamlspec"
)

const unreadable = "the YAML cannot be read: "

func TestSyntaxPositions(t *testing.T) {
	far := strings.TrimSuffix(exampleYAML, "\n") + "\n" + strings.Repeat("  - outro: Filler.\n    note: More filler.\n", 100)
	farLines := strings.Count(far, "\n")
	cases := []struct {
		name    string
		doc     string
		line    int
		column  int
		message string
	}{
		{"a second colon far from the top", far + "  - outro: The order: placed\n", farLines + 1, 12, unreadable},
		{"a short indent far from the top", far + "  - title: T\n   note: n\n", farLines + 2, 4, unreadable},
		{"a missing comma inside a multi-line flow sequence", "video: x\nscenes:\n  - flow: f\n    lanes: [\n      [a: A, b: B],\n      [c: C,\n       d: D],\n      [e: E] [f: F],\n      [g: G]\n    ]\n", 8, 14, unreadable},
		{"a mistake after a multi-line quoted string", "video: x\nscenes:\n  - title: \"é\n      x\"\n  - outro: a: b\n", 5, 12, unreadable},
		{"a mistake after a block scalar", "video: x\nscenes:\n  - title: t\n    note: |\n      block\n      text\n  - outro: o: p\n", 7, 12, unreadable},
		{"a mistake after comments holding quotes and brackets", "video: x\n# a \"quote and a [ bracket\nscenes:  # another ' quote\n  - title: t\n    note: n\n   bad: indent\n", 6, 4, unreadable},
		{"a mistake in a file with windows line endings", "video: x\r\nscenes:\r\n  - title: t\r\n    note: a: b\r\n", 4, 11, unreadable},
		{"a mistake on the first line after a byte order mark", "\ufeffvideo: x: y\n", 1, 8, unreadable},
		{"a mistake on the last line with no trailing newline", "video: x\nscenes:\n  - title: t\n  - points: p\n    items: [a, b", 5, 12, unreadable},
		{"the first of two mistakes", "video: x\nscenes:\n  - title: a: b\n  - title: c: d\n", 3, 12, unreadable},
		{"an unclosed bracket followed by a two-line quoted string", "video: x\nscenes:\n  - points: p\n    items: [a, b\n  - outro: \"two\n      lines\"\n  - title: t\n", 5, 3, unreadable},
		{"a tab in the indentation", "video: x\nscenes:\n  - title: t\n\tnote: n\n", 4, 1, "indent with spaces"},
		{"a key written twice after a byte order mark", "\ufeffvideo: x\nvideo: y\nscenes: [{outro: o}]\n", 2, 1, `"video" is written twice`},
		{"a wide character before a mistake counts as one column", "video: x\nscenes:\n  - title: 日本: x\n", 3, 12, unreadable},
		{"invalid utf-8 is reported where it starts", "video: x\nscenes:\n  - title: ok \xff\n", 3, 15, "the file is not UTF-8 text"},
		{"a raw control character is reported where it is", "video: x\nscenes:\n  - title: \x01t\n", 3, 12, "the control character U+0001"},
	}
	for _, tc := range cases {
		t.Run(tc.name+" is reported at its exact line and column", func(t *testing.T) {
			_, problems := load(t, tc.doc)

			require.NotEmpty(t, problems)
			p := problems[0]
			assert.Equal(t, [2]int{tc.line, tc.column}, [2]int{p.Line, p.Column}, p.Message)
			assert.Contains(t, p.Message, tc.message)
		})
	}

	t.Run("a nesting deeper than the bound is refused at the token that crosses it", func(t *testing.T) {
		for _, opener := range []string{"[", "{a: ", "- "} {
			doc := "video: x\nscenes: " + strings.Repeat(opener, 1001) + "\n"
			if opener == "- " {
				doc = strings.Repeat(opener, 1001) + "x\n"
			}

			_, problems := load(t, doc)

			p := only(t, problems)
			assert.Equal(t, "the YAML nests more than 1000 levels deep; a storyboard needs only a few", p.Message, opener)
			assert.Positive(t, p.Line, opener)
		}
	})

	t.Run("a nesting at the bound is read", func(t *testing.T) {
		doc := "video: x\nscenes: " + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + "\n"

		_, problems := load(t, doc)

		assert.Equal(t, "a scene should be a mapping, but it is a list", only(t, problems).Message)
	})

	t.Run("a mapping with more keys than the bound is refused at the key that crosses it", func(t *testing.T) {
		doc := "video: x\nscenes:\n  - title: t\n" + strings.Repeat("    nite: n\n", 10000)

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, "a mapping has more than 10000 keys; a storyboard needs far fewer", p.Message)
		assert.Equal(t, [2]int{10003, 9}, [2]int{p.Line, p.Column})
	})

	t.Run("many keys spread over many mappings are not bounded together", func(t *testing.T) {
		doc := "video: x\nscenes:\n" + strings.Repeat("  - outro: o\n    note: n\n", 6000)

		_, problems := load(t, doc)

		assert.Equal(t, "a storyboard needs 1 to 12 scenes; this one has 6000", only(t, problems).Message)
	})

	t.Run("keys up to the bound are read and checked", func(t *testing.T) {
		doc := "video: x\nscenes:\n  - title: t\n" + strings.Repeat("    nite: n\n", 9999)

		_, problems := load(t, doc)

		assert.Equal(t, `unknown key "nite" (did you mean "note"?)`, problems[0].Message)
	})

	t.Run("a tag is refused at the tag", func(t *testing.T) {
		doc := "video: !!str v\nscenes: [{outro: o}]\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `tags such as "!!str" are not allowed; write the value out`, p.Message)
		assertAt(t, doc, "!!str", p)
	})

	t.Run("an empty document after the first is still a second document", func(t *testing.T) {
		doc := "video: x\nscenes: [{outro: o}]\n---\n"

		_, problems := load(t, doc)

		assert.Equal(t, [2]int{3, 1}, [2]int{only(t, problems).Line, only(t, problems).Column})
	})

	t.Run("a document after an end marker is a second document, refused where it starts", func(t *testing.T) {
		doc := "video: x\nscenes: [{outro: o}]\n...\nvideo: y\n"

		_, problems := load(t, doc)

		p := only(t, problems)
		assert.Equal(t, `a storyboard is one YAML document; remove everything after the first "---"`, p.Message)
		assert.Equal(t, [2]int{4, 1}, [2]int{p.Line, p.Column})
	})

	t.Run("a version directive before the first marker is one document", func(t *testing.T) {
		_, problems := load(t, "%YAML 1.2\n---\nvideo: x\nscenes: [{outro: o}]\n")

		assert.Empty(t, problems)
	})

	t.Run("a very long parser message is cut short", func(t *testing.T) {
		_, problems := load(t, "%YAML 1."+strings.Repeat("9", 400)+"\n---\nvideo: x\n")

		p := only(t, problems)
		assert.True(t, strings.HasPrefix(p.Message, unreadable), p.Message)
		assert.True(t, strings.HasSuffix(p.Message, "…"), p.Message)
		assert.LessOrEqual(t, len([]rune(p.Message)), len([]rune(unreadable))+201)
		assert.Equal(t, [2]int{1, 7}, [2]int{p.Line, p.Column})
	})

	t.Run("a document end marker alone is not a second document", func(t *testing.T) {
		_, problems := load(t, "video: x\nscenes: [{outro: o}]\n...\n")

		assert.Empty(t, problems)
	})
}

func TestReviewProbes(t *testing.T) {
	want := map[string]string{
		"anchors.yaml":        "1:8: anchors and aliases are not allowed; write the value out",
		"backwards.yaml":      `8:16: no edge goes from "b" to "a"`,
		"badutf.yaml":         "3:12: the file is not UTF-8 text; save it as UTF-8",
		"blockscalar.yaml":    "valid",
		"bom.yaml":            "valid",
		"colon.yaml":          "1:8: " + unreadable + "mapping value is not allowed in this context",
		"comment.yaml":        "1:1: the file is empty; a storyboard needs video and scenes",
		"complexkey.yaml":     "3:1: " + unreadable + "found an invalid key for this map",
		"crlf.yaml":           "valid",
		"ctrl.yaml":           "valid",
		"dashes.yaml":         "1:1: the file is empty; a storyboard needs video and scenes",
		"dupkey.yaml":         `2:1: "video" is written twice`,
		"emoji.yaml":          "valid",
		"empty.yaml":          "1:1: the file is empty; a storyboard needs video and scenes",
		"emptyscene.yaml":     "3:4: a scene should be a mapping, but it is empty",
		"indent.yaml":         "6:4: " + unreadable + "value is not allowed in this context",
		"keys.yaml":           `1:1: unknown key "Video" (did you mean "video"?)`,
		"list.yaml":           "1:1: the storyboard should be a mapping with video, theme and scenes, but it is a list",
		"merge.yaml":          `2:1: unknown key "<<"`,
		"nm1.yaml":            "5:3: " + unreadable + "',' or ']' must be specified",
		"nullvals.yaml":       "6:10: a node is written id: Label, as in cart: Cart",
		"ok.yaml":             "valid",
		"q_deep_flow.yaml":    "2:1009: the YAML nests more than 1000 levels deep; a storyboard needs only a few",
		"q_docend.yaml":       "valid",
		"q_far_colonsay.yaml": "33:14: " + unreadable + "mapping value is not allowed in this context",
		"q_far_hash.yaml":     "30:5: " + unreadable + "',' or ']' must be specified",
		"q_far_indent.yaml":   "42:8: " + unreadable + "value is not allowed in this context",
		"q_far_quote.yaml":    "32:9: " + unreadable + "could not find end character of double-quoted text",
		"q_far_tab.yaml":      "28:1: " + unreadable + "found character '\t' that cannot start any token; indent with spaces, YAML does not allow tabs",
		"q_l1.yaml":           "2:1: " + unreadable + "',' or ']' must be specified",
		"q_nullpos.yaml":      "3:11: the title scene needs a heading",
		"rawctrl.yaml":        "3:12: the file holds the control character U+0001; remove it",
		"rules.yaml":          "5:7: a flow needs 1 to 3 lanes; this one has 4",
		"scalar.yaml":         "1:1: the storyboard should be a mapping with video, theme and scenes, but it is text",
		"tab.yaml":            "3:1: " + unreadable + "found character '\t' that cannot start any token; indent with spaces, YAML does not allow tabs",
		"tags.yaml":           `1:8: tags such as "!!binary" are not allowed; write the value out`,
		"trailing.yaml":       `4:1: a storyboard is one YAML document; remove everything after the first "---"`,
		"twodocs.yaml":        `4:1: a storyboard is one YAML document; remove everything after the first "---"`,
		"types.yaml":          `1:8: "video" should be text, but it is a list`,
		"types2.yaml":         `3:11: "flow" should be text, but it is a list`,
		"unclosed.yaml":       "6:5: " + unreadable + "',' or ']' must be specified",
		"yes.yaml":            `5:28: the node "n" needs a label`,
	}
	files, err := filepath.Glob(filepath.Join("testdata", "probes", "*.yaml"))
	require.NoError(t, err)
	require.Len(t, files, len(want))
	for _, file := range files {
		name := filepath.Base(file)
		t.Run("the probe "+name+" gives its first problem at the parser's position", func(t *testing.T) {
			expected, ok := want[name]
			require.True(t, ok, "no expectation for %s", name)

			_, err := yamlspec.Source{}.Load(context.Background(), file)

			if expected == "valid" {
				assert.NoError(t, err)
				return
			}
			var invalid *storyboard.Invalid
			require.ErrorAs(t, err, &invalid)
			p := invalid.Problems[0]
			assert.Equal(t, expected, fmt.Sprintf("%d:%d: %s", p.Line, p.Column, p.Message))
		})
	}
}

func TestLoadTimeBound(t *testing.T) {
	const limit = 1 << 20
	fill := func(head string, unit string, tail string) string {
		n := (limit - 64 - len(head) - len(tail)) / len(unit)
		return head + strings.Repeat(unit, n) + tail
	}
	items := "video: x\nscenes:\n  - points: p\n    items:\n"
	var keys strings.Builder
	keys.WriteString("video: x\nscenes:\n  - title: t\n")
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&keys, "    k%d: v\n", i)
	}
	var indent strings.Builder
	for i := 0; indent.Len() < limit-4000; i++ {
		indent.WriteString(strings.Repeat(" ", i) + "- \n")
	}
	cases := map[string]string{
		"a long last line with a stray colon":           fill(items, "      - an item of text\n", "      - "+strings.Repeat("a", 2000)+": b: c\n"),
		"a longer last line with a stray colon":         fill(items, "      - an item of text\n", "      - "+strings.Repeat("a", 20000)+": b: c\n"),
		"one line of a mebibyte with a stray colon":     "video: " + strings.Repeat("x", limit-100) + ": y\nscenes: []\n",
		"one line of a mebibyte":                        "video: " + strings.Repeat("x", limit-100) + "\nscenes: [{title: t}]\n",
		"a mebibyte of opening square brackets":         strings.Repeat("[", limit),
		"a mebibyte of opening curly brackets":          fill("", "{a: ", ""),
		"a mebibyte of dashes on one line":              fill("", "- ", ""),
		"a mebibyte of question marks on one line":      fill("", "? ", ""),
		"a mebibyte of compact nesting broken by lines": fill("", strings.Repeat("- ", 999)+"x\n", ""),
		"a mebibyte of indentation":                     indent.String(),
		"twenty thousand keys":                          keys.String(),
		"a mebibyte of one key written again and again": fill("video: x\nscenes:\n  - title: t\n", "    nite: n\n", ""),
		"a mistake on the last line":                    fill(items, "      - an item of text\n", "      - bad: x: y\n"),
		"an unclosed quote on the last line":            fill(items, "      - an item of text\n", "      - \"never closed\n"),
		"many multi-line quoted strings":                fill(items, "      - \"a\n        b\"\n", "      - bad: x: y\n"),
		"one flow mapping of many keys":                 "video: x\nscenes: [{title: t, " + strings.Repeat("nite: n, ", (limit-100)/9) + "note: n}]\n",
		"one flow list of many scenes":                  "video: x\nscenes: [" + strings.Repeat("{title: t}, ", (limit-100)/12) + "{title: t} {title: u}]\n",
	}
	dir := t.TempDir()
	for name, doc := range cases {
		t.Run(name+" loads or fails well under a second", func(t *testing.T) {
			require.LessOrEqual(t, len(doc), limit)
			path := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".yaml")
			require.NoError(t, os.WriteFile(path, []byte(doc), 0o600))

			start := time.Now()
			_, _ = yamlspec.Source{}.Load(context.Background(), path)

			assert.Less(t, time.Since(start), slowdown*500*time.Millisecond)
		})
	}
}
