package localgit

import (
	"regexp"
	"strings"
)

var urlCredRe = regexp.MustCompile(`(?i)\b(https?://)[^/\s@]+@`)

// RedactURLCreds masks userinfo in http(s) URLs so embedded credentials never
// reach API responses, activity logs, or error messages.
func RedactURLCreds(s string) string {
	if !strings.Contains(s, "://") {
		return s
	}
	return urlCredRe.ReplaceAllString(s, "$1***@")
}

// ValidBranchName accepts conservative branch names that match git ref rules
// closely enough to reject option-like or refspec-injecting input.
func ValidBranchName(branch string) bool {
	if branch == "" || len(branch) > 255 || strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, "/") || strings.HasSuffix(branch, "/") {
		return false
	}
	if strings.Contains(branch, "..") || strings.Contains(branch, "//") || strings.Contains(branch, "@{") || strings.HasSuffix(branch, ".lock") {
		return false
	}
	for _, r := range branch {
		if r <= 0x20 || r == 0x7f || strings.ContainsRune(" ~^:?*[\\\"'", r) {
			return false
		}
	}
	for _, seg := range strings.Split(branch, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") || strings.HasSuffix(seg, ".") {
			return false
		}
	}
	return true
}
