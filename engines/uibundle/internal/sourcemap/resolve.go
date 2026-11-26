package sourcemap

import (
	"regexp"
	"strings"
)

// The functions in this file port @jridgewell/resolve-uri 3.1.2 for the
// case trace-mapping uses when no map URL is given: resolving a source
// against an empty base, which normalizes its path.

type urlType int

const (
	urlEmpty urlType = iota + 1
	urlHash
	urlQuery
	urlRelativePath
	urlAbsolutePath
	urlSchemeRelative
	urlAbsolute
)

type parsedURL struct {
	scheme, user, host, port, path, query, hash string
	kind                                        urlType
}

// JavaScript's "." does not match line terminators.
const anyCharacter = `[^\n\r\x{2028}\x{2029}]`

var (
	schemeRegex = regexp.MustCompile(`^[\w+.-]+://`)
	urlRegex    = regexp.MustCompile(`^([\w+.-]+:)//([^@/#?]*@)?(\[[^\]]+\]|[^:/#?]*)(:\d+)?(/[^#?]*)?(\?[^#]*)?(#` + anyCharacter + `*)?`)
	relativeRe  = regexp.MustCompile(`^[.?#]`)
)

func parseAbsoluteURL(input string) *parsedURL {
	m := urlRegex.FindStringSubmatch(input)
	path := m[5]
	if path == "" {
		path = "/"
	}
	return &parsedURL{scheme: m[1], user: m[2], host: m[3], port: m[4], path: path, query: m[6], hash: m[7], kind: urlAbsolute}
}

// parseFileURL matches
// /^file:(?:\/\/((?![a-z]:)[^/#?]*)?)?(\/?[^#?]*)(\?[^#]*)?(#.*)?/i,
// whose lookahead Go's regexp package does not support.
func parseFileURL(input string) *parsedURL {
	rest := input[len("file:"):]
	host := ""
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		driveLetter := len(rest) >= 2 && isASCIILetter(rest[0]) && rest[1] == ':'
		if !driveLetter {
			end := strings.IndexAny(rest, "/#?")
			if end < 0 {
				end = len(rest)
			}
			host, rest = rest[:end], rest[end:]
		}
	}
	end := strings.IndexAny(rest, "#?")
	if end < 0 {
		end = len(rest)
	}
	path, rest := rest[:end], rest[end:]
	query := ""
	if strings.HasPrefix(rest, "?") {
		end := strings.IndexByte(rest, '#')
		if end < 0 {
			end = len(rest)
		}
		query, rest = rest[:end], rest[end:]
	}
	hash := ""
	if strings.HasPrefix(rest, "#") {
		end := strings.IndexAny(rest, "\n\r  ")
		if end < 0 {
			end = len(rest)
		}
		hash = rest[:end]
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return &parsedURL{scheme: "file:", host: host, path: path, query: query, hash: hash, kind: urlAbsolute}
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func parseURL(input string) *parsedURL {
	if strings.HasPrefix(input, "//") {
		u := parseAbsoluteURL("http:" + input)
		u.scheme = ""
		u.kind = urlSchemeRelative
		return u
	}
	if strings.HasPrefix(input, "/") {
		u := parseAbsoluteURL("http://foo.com" + input)
		u.scheme = ""
		u.host = ""
		u.kind = urlAbsolutePath
		return u
	}
	if strings.HasPrefix(input, "file:") {
		return parseFileURL(input)
	}
	if schemeRegex.MatchString(input) {
		return parseAbsoluteURL(input)
	}
	u := parseAbsoluteURL("http://foo.com/" + input)
	u.scheme = ""
	u.host = ""
	switch {
	case input == "":
		u.kind = urlEmpty
	case strings.HasPrefix(input, "?"):
		u.kind = urlQuery
	case strings.HasPrefix(input, "#"):
		u.kind = urlHash
	default:
		u.kind = urlRelativePath
	}
	return u
}

func normalizePath(u *parsedURL, kind urlType) {
	rel := kind <= urlRelativePath
	pieces := strings.Split(u.path, "/")
	pointer := 1
	positive := 0
	addTrailingSlash := false
	for i := 1; i < len(pieces); i++ {
		piece := pieces[i]
		if piece == "" {
			addTrailingSlash = true
			continue
		}
		addTrailingSlash = false
		if piece == "." {
			continue
		}
		if piece == ".." {
			if positive > 0 {
				addTrailingSlash = true
				positive--
				pointer--
			} else if rel {
				pieces[pointer] = piece
				pointer++
			}
			continue
		}
		pieces[pointer] = piece
		pointer++
		positive++
	}
	var path strings.Builder
	for i := 1; i < pointer; i++ {
		path.WriteString("/")
		path.WriteString(pieces[i])
	}
	p := path.String()
	if p == "" || (addTrailingSlash && !strings.HasSuffix(p, "/..")) {
		p += "/"
	}
	u.path = p
}

// resolveURI resolves input against an empty base.
func resolveURI(input string) string {
	if input == "" {
		return ""
	}
	u := parseURL(input)
	kind := u.kind
	normalizePath(u, kind)
	queryHash := u.query + u.hash
	switch kind {
	case urlHash, urlQuery:
		return queryHash
	case urlRelativePath:
		path := u.path[1:]
		if path == "" {
			if queryHash != "" {
				return queryHash
			}
			return "."
		}
		if relativeRe.MatchString(input) && !relativeRe.MatchString(path) {
			return "./" + path + queryHash
		}
		return path + queryHash
	case urlAbsolutePath:
		return u.path + queryHash
	}
	return u.scheme + "//" + u.user + u.host + u.port + u.path + queryHash
}
