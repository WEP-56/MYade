package agent

import (
	"regexp"
	"strings"
)

// Provider errors may echo request headers or URLs into persistent chat history.
var credential = regexp.MustCompile(`(?i)(bearer\s+|(?:authorization|x-api-key|api[_-]?key|access_token|refresh_token|auth_token|password|secret|token)["']?\s*[:=]\s*["']?(?:bearer\s+)?|\bsk-)[^\s"',;&}]+`)
var userinfo = regexp.MustCompile(`(https?://)[^/\s@]+@`)

func diagnostic(text string) string {
	text = strings.TrimSpace(text)
	text = credential.ReplaceAllString(text, "${1}[已隐藏]")
	text = userinfo.ReplaceAllString(text, "${1}[已隐藏]@")
	if r := []rune(text); len(r) > 1500 {
		return string(r[:1500]) + "…"
	}
	return text
}

// MobileLiteral reports whether a visible request can be shown verbatim
// without surfacing a credential or a previously masked field. Do not send a
// redacted or abbreviated prompt and then ask for blind approval.
func MobileLiteral(text string) bool {
	return !credential.MatchString(text) && !userinfo.MatchString(text)
}
