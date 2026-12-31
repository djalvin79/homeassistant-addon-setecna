package scraper

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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

func TestLoginSwitchesServerAfterThreeFailures(t *testing.T) {
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer unavailable.Close()

	s := new(Scraper)
	s.Init("TEST_SYSTEM", false, "")
	s.servers = []string{unavailable.URL, "https://api.s5a.eu"}
	s.client.Timeout = time.Second
	s.setServerURLs("TEST_SYSTEM")

	for i := 0; i < failoverLimit; i++ {
		if err := s.Login("user", "password"); err == nil {
			t.Fatal("expected login failure")
		}
	}
	if s.activeServer != 1 {
		t.Fatalf("active server = %d, want 1 after %d failures", s.activeServer, failoverLimit)
	}
	if s.loginURL != "https://api.s5a.eu/login" {
		t.Fatalf("login URL = %q, want API fallback", s.loginURL)
	}
}
