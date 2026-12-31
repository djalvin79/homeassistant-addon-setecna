package scraper

import (
	"testing"
)

func TestNormalizeServerURL(t *testing.T) {
	tests := []struct{ input, want string }{
		{"custom.example.com", "https://custom.example.com"},
		{"https://custom.example.com/", "https://custom.example.com"},
		{"http://127.0.0.1:8080/reg", "http://127.0.0.1:8080/reg"},
		{"", ""},
		{"ftp://bad.example.com", ""},
	}
	for _, tt := range tests {
		if got := normalizeServerURL(tt.input); got != tt.want {
			t.Errorf("normalizeServerURL(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestAdditionalServersAreAppendedAndDeduplicated(t *testing.T) {
	s := new(Scraper)
	s.Init("TEST_SYSTEM", false, "https://extra.example.com, api.s5a.eu;https://backup.example.com")
	if len(s.servers) != 4 {
		t.Fatalf("got %d servers, want 4: %#v", len(s.servers), s.servers)
	}
	if s.servers[0] != primaryBaseURL || s.servers[1] != apiBaseURL {
		t.Fatalf("default servers are not first: %#v", s.servers)
	}
	if s.servers[2] != "https://extra.example.com" || s.servers[3] != "https://backup.example.com" {
		t.Fatalf("unexpected additional server order: %#v", s.servers)
	}
}
