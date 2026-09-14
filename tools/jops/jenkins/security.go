package jenkins

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Redact is defense in depth, not a guarantee for arbitrary application logs.
// Callers should select metadata and keep secrets out of Jenkins console output.
func (c *Client) Redact(s string) string {
	for _, value := range []string{c.secret, base64.StdEncoding.EncodeToString([]byte(c.username + ":" + c.secret))} {
		if value != "" && c.secret != "" {
			s = strings.ReplaceAll(s, value, "[REDACTED]")
			s = strings.ReplaceAll(s, url.QueryEscape(value), "[REDACTED]")
		}
	}
	return Redact(s)
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)(Bearer|Basic)\s+[A-Za-z0-9+/=_\-.]+`),
	regexp.MustCompile(`(?i)(["']?(?:password|passwd|token|api[_-]?key|secret|crumb|authorization|cookie|set-cookie)["']?\s*[:=]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s,;<]+)`),
}

func Redact(s string) string {
	s = secretPatterns[0].ReplaceAllString(s, "[REDACTED PRIVATE KEY]")
	s = secretPatterns[1].ReplaceAllString(s, "$1 [REDACTED]")
	return secretPatterns[2].ReplaceAllString(s, `${1}"[REDACTED]"`)
}

// PublicHeaders deliberately selects protocol metadata rather than attempting
// to enumerate every secret-bearing header a plugin or proxy could invent.
func (c *Client) PublicHeaders(h http.Header) http.Header {
	out := make(http.Header)
	for _, key := range []string{"Content-Type", "Content-Length", "X-Jenkins", "X-Text-Size", "X-More-Data", "Retry-After"} {
		if value := h.Get(key); value != "" {
			out.Set(key, c.Redact(value))
		}
	}
	if location := h.Get("Location"); location != "" {
		if u, err := url.Parse(location); err == nil {
			u.User, u.RawQuery, u.Fragment = nil, "", ""
			out.Set("Location", c.Redact(u.String()))
		}
	}
	return out
}
