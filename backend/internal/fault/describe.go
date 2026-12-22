package fault

import (
	"io/fs"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
)

// maxDescription bounds a description, so an error that quotes its input
// cannot fill the log.
const maxDescription = 600

// Describe is err's message followed by the causes the message does not
// show, for the server log and the commands' standard error. It never goes
// into a response, a stored row or an alert. Addresses keep only their
// scheme and host, paths only their last element, and credentials are
// removed (see Redact); the text is one line of bounded length.
func Describe(err error) string {
	return clip(strings.Join(strings.Fields(describe(err, 0)), " "))
}

func clip(text string) string {
	runes := []rune(text)
	if len(runes) <= maxDescription {
		return text
	}
	return string(runes[:maxDescription]) + "…"
}

func describe(err error, depth int) string {
	if err == nil || depth > maxDepth {
		return ""
	}
	text, complete := message(err, depth)
	if complete {
		return text
	}
	return withCauses(err, text, depth)
}

// message is err's own text without credentials and directories, and whether
// it already covers everything below err.
func message(err error, depth int) (text string, complete bool) {
	if text, complete = structured(err, depth); complete {
		return text, true
	}
	return Redact(replaceStructured(err, err.Error(), depth)), false
}

// withCauses appends to text what the errors below err add to it: most
// wrappers already show what they wrap.
func withCauses(err error, text string, depth int) string {
	for _, child := range children(err) {
		if child == nil || depth > maxDepth {
			continue
		}
		own, complete := message(child, depth+1)
		if own != "" && !strings.Contains(text, own) {
			text += ": " + own
		}
		if !complete {
			text = withCauses(child, text, depth+1)
		}
	}
	return text
}

// structured rebuilds the message of an error type that names an address or
// a path, so nothing depends on how that value was written.
func structured(err error, depth int) (string, bool) {
	switch e := err.(type) {
	case *url.Error:
		// Parsing quotes the part it rejected, which may be a credential.
		if e.Op == "parse" {
			return "parse: invalid address", true
		}
		text := e.Op
		if target, parseErr := url.Parse(e.URL); parseErr == nil && target.Host != "" {
			text += " " + target.Scheme + "://" + target.Host
		}
		return text + ": " + describe(e.Err, depth+1), true
	case *fs.PathError:
		return e.Op + " " + base(e.Path) + ": " + describe(e.Err, depth+1), true
	case *os.LinkError:
		return e.Op + " " + base(e.Old) + " " + base(e.New) + ": " + describe(e.Err, depth+1), true
	}
	return "", false
}

func base(name string) string { return path.Base(strings.ReplaceAll(name, `\`, "/")) }

// replaceStructured rewrites the structured errors err's message quotes.
func replaceStructured(err error, text string, depth int) string {
	for _, child := range children(err) {
		if child == nil || depth > maxDepth {
			continue
		}
		if safe, special := structured(child, depth+1); special {
			text = strings.ReplaceAll(text, child.Error(), safe)
			continue
		}
		text = replaceStructured(child, text, depth+1)
	}
	return text
}

const removed = "[redacted]"

var redactions = []struct {
	pattern *regexp.Regexp
	with    string
}{
	// A header takes the rest of its line: cookies hold several pairs.
	{regexp.MustCompile(`(?i)\b((?:set-)?cookie|(?:proxy-)?authorization)("?\s*[:=]\s*)[^\r\n]+`), "${1}${2}" + removed},
	{regexp.MustCompile(`[^\s"'/@=]+:[^\s"'/@]+@`), removed + "@"},
	{regexp.MustCompile(`\?[^\s"'=?]+=[^\s"']*`), "?" + removed},
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[^\s"',;]+`), "${1} " + removed},
	{regexp.MustCompile(`(?i)([\w-]*(?:token|secret|password|passwd|passphrase|api[_-]?key|access[_-]?key|credential|signature|sessdata|bili_jct|session[_-]?id)[\w-]*"?\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s"'&;,]+)`), "${1}" + removed},
	{regexp.MustCompile(`\bsk-[\w-]{8,}`), removed},
	{regexp.MustCompile(`\beyJ[\w-]+\.[\w-]+\.[\w-]*`), removed},
	{regexp.MustCompile(`\b\d{6,}:[\w-]{30,}`), removed},
	// An absolute path keeps its last element.
	{regexp.MustCompile(`(^|[\s"'=(:])(?:[A-Za-z]:[\\/]|/)(?:[^\s"':\\/]+[\\/])*([^\s"':\\/]+)`), "${1}${2}"},
}

var address = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)([^\s"'<>]*)`)

// origin keeps an address's scheme and host. Its path may be the secret, as
// a bot token or a webhook's is.
func origin(match string) string {
	scheme, rest, _ := strings.Cut(match, "://")
	authority, tail := rest, ""
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority, tail = rest[:end], rest[end:]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		authority = authority[at+1:]
	} else if strings.Contains(authority, ":") && strings.Contains(tail, "@") {
		// A password with an unescaped delimiter ends the authority early.
		authority = removed
	}
	return scheme + "://" + authority
}

// Redact removes credentials, address paths and queries, and directories
// from text. It is a safety net for text whose origin is unknown: code that
// holds a secret still never puts it in an error or a log.
func Redact(text string) string {
	text = address.ReplaceAllStringFunc(text, origin)
	for _, rule := range redactions {
		text = rule.pattern.ReplaceAllString(text, rule.with)
	}
	return text
}
