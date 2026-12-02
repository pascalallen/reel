package yamlspec

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

const (
	maxSyntax        = 200
	locateByteBudget = 8 << 20
	locateMinProbes  = 6
	locateMaxProbes  = 400
	colonMessage     = "mapping values are not allowed in this context"
)

var syntaxPrefix = regexp.MustCompile(`^(yaml: )?(line \d+: )?`)

func streamError(data []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for i := 0; i < 2; i++ {
		var n yaml.Node
		if err := dec.Decode(&n); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
	return nil
}

func syntaxMessage(err error) string {
	return syntaxPrefix.ReplaceAllString(err.Error(), "")
}

type locator struct {
	data    []byte
	offsets []int
	message string
}

func newLocator(data []byte, err error) *locator {
	l := &locator{data: data, message: syntaxMessage(err)}
	l.offsets = append(l.offsets, 0)
	for i, b := range data {
		if b == '\n' {
			l.offsets = append(l.offsets, i+1)
		}
	}
	if l.offsets[len(l.offsets)-1] != len(data) {
		l.offsets = append(l.offsets, len(data))
	}
	return l
}

func (l *locator) lines() int {
	return len(l.offsets) - 1
}

func (l *locator) fails(prefix []byte) bool {
	err := streamError(prefix)
	return err != nil && syntaxMessage(err) == l.message
}

func (l *locator) failsAt(k int) bool {
	return l.fails(l.data[:l.offsets[k]])
}

func (l *locator) line() int {
	n := l.lines()
	if n < 2 {
		return 1
	}
	probes := min(max(locateByteBudget/max(len(l.data), 1), locateMinProbes), locateMaxProbes)
	stride := max(1, (n+probes-1)/probes)
	hi := n
	for hi-stride >= 1 && l.failsAt(hi-stride) {
		hi -= stride
	}
	lo := 0
	if hi-stride >= 1 {
		lo = hi - stride
	}
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if l.failsAt(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

func (l *locator) text(line int) []byte {
	return bytes.TrimRight(l.data[l.offsets[line-1]:l.offsets[line]], "\r\n")
}

func (l *locator) column(line int) int {
	text := l.text(line)
	indent := len(text) - len(bytes.TrimLeft(text, " \t"))
	if tab := bytes.IndexByte(text[:indent], '\t'); tab >= 0 && (strings.Contains(l.message, "tab") || strings.Contains(l.message, "cannot start any token")) {
		return utf8.RuneCount(text[:tab]) + 1
	}
	if l.message == colonMessage {
		base := l.data[:l.offsets[line-1]]
		for j := range string(text) {
			end := j + utf8.RuneLen([]rune(string(text[j:]))[0])
			if l.fails(append(append([]byte{}, base...), text[:end]...)) {
				return utf8.RuneCount(text[:end])
			}
		}
	}
	if strings.Contains(l.message, "expected ',' or") || l.message == "found unexpected end of stream" {
		if col := openerColumn(string(text)); col > 0 {
			return col
		}
	}
	return utf8.RuneCount(text[:indent]) + 1
}

func openerColumn(text string) int {
	var open []int
	quote := rune(0)
	quoteAt := 0
	previous := rune(0)
	column := 0
	for _, r := range text {
		column++
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '#' && (previous == 0 || previous == ' ' || previous == '\t'):
			goto done
		case (r == '"' || r == '\'') && strings.ContainsRune("\x00 \t:-[{,", previous):
			quote, quoteAt = r, column
		case r == '[' || r == '{':
			open = append(open, column)
		case (r == ']' || r == '}') && len(open) > 0:
			open = open[:len(open)-1]
		}
		previous = r
	}
done:
	if quote != 0 {
		return quoteAt
	}
	if len(open) > 0 {
		return open[len(open)-1]
	}
	return 0
}

func locateSyntax(data []byte, err error) location {
	l := newLocator(data, err)
	line := l.line()
	return location{line: line, column: l.column(line)}
}

func syntaxProblem(data []byte, err error) storyboard.Problem {
	l := newLocator(data, err)
	line := l.line()
	at := location{line: line, column: l.column(line)}
	msg := syntaxMessage(err)
	if utf8.RuneCountInString(msg) > maxSyntax {
		msg = string([]rune(msg)[:maxSyntax]) + "…"
	}
	msg = "the YAML cannot be read: " + msg
	if text := l.text(line); bytes.IndexByte(text[:len(text)-len(bytes.TrimLeft(text, " \t"))], '\t') >= 0 {
		msg += "; indent with spaces, YAML does not allow tabs"
	}
	return storyboard.Problem{Message: msg, Line: at.line, Column: at.column}
}
