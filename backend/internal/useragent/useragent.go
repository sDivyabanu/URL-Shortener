// Package useragent reduces User-Agent and Referer headers to coarse,
// privacy-preserving categories. Raw header values are never stored.
package useragent

import (
	"net/url"
	"strings"
)

// Info is the coarse classification of a client.
type Info struct {
	DeviceType string // desktop | mobile | tablet | bot | unknown
	Browser    string
	OS         string
}

var botMarkers = []string{"bot", "crawler", "spider", "slurp", "curl/", "wget/", "python-requests",
	"go-http-client", "headless", "facebookexternalhit", "preview", "httpclient", "okhttp"}

// Parse classifies a User-Agent string.
func Parse(ua string) Info {
	s := strings.ToLower(ua)
	if strings.TrimSpace(s) == "" {
		return Info{DeviceType: "unknown", Browser: "Other", OS: "Other"}
	}
	info := Info{Browser: browser(s), OS: osName(s)}
	switch {
	case containsAny(s, botMarkers...):
		info.DeviceType = "bot"
	case strings.Contains(s, "ipad") || strings.Contains(s, "tablet") ||
		(strings.Contains(s, "android") && !strings.Contains(s, "mobile")):
		info.DeviceType = "tablet"
	case containsAny(s, "mobi", "iphone", "ipod", "android", "windows phone"):
		info.DeviceType = "mobile"
	default:
		info.DeviceType = "desktop"
	}
	return info
}

func browser(s string) string {
	switch {
	case strings.Contains(s, "edg/") || strings.Contains(s, "edge/"):
		return "Edge"
	case strings.Contains(s, "opr/") || strings.Contains(s, "opera"):
		return "Opera"
	case strings.Contains(s, "samsungbrowser"):
		return "Samsung Internet"
	case strings.Contains(s, "firefox/") || strings.Contains(s, "fxios/"):
		return "Firefox"
	case strings.Contains(s, "chrome/") || strings.Contains(s, "crios/") || strings.Contains(s, "chromium"):
		return "Chrome"
	case strings.Contains(s, "safari/"):
		return "Safari"
	default:
		return "Other"
	}
}

func osName(s string) string {
	switch {
	case strings.Contains(s, "windows"):
		return "Windows"
	case containsAny(s, "iphone", "ipad", "ipod"):
		return "iOS"
	case strings.Contains(s, "mac os") || strings.Contains(s, "macintosh"):
		return "macOS"
	case strings.Contains(s, "android"):
		return "Android"
	case strings.Contains(s, "cros"):
		return "ChromeOS"
	case strings.Contains(s, "linux"):
		return "Linux"
	default:
		return "Other"
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ReferrerDomain extracts only the host from a Referer header, dropping the
// path and query string which may contain personal data. Returns "" for
// direct traffic or unparsable values.
func ReferrerDomain(ref string) string {
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if len(host) > 253 {
		return ""
	}
	return host
}
