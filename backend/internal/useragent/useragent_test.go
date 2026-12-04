package useragent

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		ua   string
		want Info
	}{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36",
			Info{"desktop", "Chrome", "Windows"}},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36 Edg/126.0",
			Info{"desktop", "Edge", "Windows"}},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
			Info{"mobile", "Safari", "iOS"}},
		{"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/604.1",
			Info{"tablet", "Safari", "iOS"}},
		{"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Mobile Safari/537.36",
			Info{"mobile", "Chrome", "Android"}},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 14.5; rv:127.0) Gecko/20100101 Firefox/127.0",
			Info{"desktop", "Firefox", "macOS"}},
		{"Googlebot/2.1 (+http://www.google.com/bot.html)", Info{"bot", "Other", "Other"}},
		{"curl/8.5.0", Info{"bot", "Other", "Other"}},
		{"", Info{"unknown", "Other", "Other"}},
	}
	for _, tt := range tests {
		if got := Parse(tt.ua); got != tt.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.ua, got, tt.want)
		}
	}
}

func TestReferrerDomain(t *testing.T) {
	cases := map[string]string{
		"":                                       "",
		"https://www.google.com/search?q=secret": "google.com",
		"http://news.ycombinator.com/item?id=1":  "news.ycombinator.com",
		"android-app://com.slack":                "",
		"not a url %%":                           "",
	}
	for in, want := range cases {
		if got := ReferrerDomain(in); got != want {
			t.Errorf("ReferrerDomain(%q) = %q, want %q", in, got, want)
		}
	}
}
