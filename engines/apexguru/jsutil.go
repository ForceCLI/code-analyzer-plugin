package apexguru

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// clock gives the time, waits between polls, and times the scan.
type clock interface {
	Now() time.Time
	// Sleep waits for d, and returns early with the error of ctx when ctx
	// is done.
	Sleep(ctx context.Context, d time.Duration) error
	// After returns a channel that receives once d has passed.
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// milliseconds converts a number of milliseconds to a duration.
func milliseconds(ms float64) time.Duration {
	return time.Duration(ms * float64(time.Millisecond))
}

// truthy reports whether JavaScript treats a JSON value as true.
func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0 && !math.IsNaN(v)
	}
	return true
}

// property reads key of a parsed JSON value as JavaScript's value.key
// does: a value that is not an object has no properties, and reading a
// property of null fails with JavaScript's TypeError message.
func property(value any, key string) (any, bool, error) {
	if value == nil {
		return nil, false, fmt.Errorf("Cannot read properties of null (reading '%s')", key)
	}
	object, ok := value.(*engineapi.ConfigObject)
	if !ok {
		return nil, false, nil
	}
	v, present := object.Get(key)
	return v, present, nil
}

// optionalProperty reads key as JavaScript's value?.key does.
func optionalProperty(value any, key string) (any, bool) {
	v, present, err := property(value, key)
	if err != nil {
		return nil, false
	}
	return v, present
}

// parseJSONBody parses a response body as Response.json() does.
func parseJSONBody(body []byte) (any, error) {
	text := bodyText(body)
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("Unexpected end of JSON input")
	}
	value, err := engineapi.ParseJSON([]byte(text))
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, errors.New("Unexpected end of JSON input")
		}
		return nil, err
	}
	return value, nil
}

// bodyText decodes a response body as Response.text() does: as UTF-8 with
// a leading byte order mark removed and invalid bytes replaced.
func bodyText(body []byte) string {
	text := strings.TrimPrefix(string(body), "\ufeff")
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	return text
}

// jsWhitespace is the set of characters JavaScript's \s and trim() match.
const jsWhitespace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

var jsWhitespaceRun = regexp.MustCompile(`[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)

func jsTrim(s string) string {
	return strings.Trim(s, jsWhitespace)
}

// utf16Length returns the length of s as JavaScript counts it.
func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// utf16Prefix returns the first n UTF-16 code units of s, as
// String.prototype.slice(0, n) does.
func utf16Prefix(s string, n int) string {
	units := utf16.Encode([]rune(s))
	if len(units) <= n {
		return s
	}
	return string(utf16.Decode(units[:n]))
}
