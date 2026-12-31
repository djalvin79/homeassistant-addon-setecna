package scraper

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Ingordigia/homeassistant-addon-setecna/models"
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

func TestLoginSwitchesAfterOneFailureAndUsesFallback(t *testing.T) {
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer unavailable.Close()

	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><meta name="csrf-token" content="test-token"></head><body></body></html>`))
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	defer fallback.Close()

	s := new(Scraper)
	s.Init("TEST_SYSTEM", false, "")
	s.servers = []string{unavailable.URL, fallback.URL}
	s.client.Timeout = time.Second
	s.setServerURLs("TEST_SYSTEM")

	if err := s.Login("user", "password"); err == nil {
		t.Fatal("expected primary login failure")
	}
	if s.activeServer != 1 {
		t.Fatalf("active server = %d, want 1 after the first failed attempt", s.activeServer)
	}
	if s.loginURL != fallback.URL+"/login" {
		t.Fatalf("login URL = %q, want fallback endpoint", s.loginURL)
	}
	if err := s.Login("user", "password"); err != nil {
		t.Fatalf("fallback login failed: %v", err)
	}
}

func TestPrimaryProbeRunsEveryTwoMinutesAndReturnsOnRecovery(t *testing.T) {
	requests := 0
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><head><meta name="csrf-token" content="test-token"></head><body></body></html>`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer primary.Close()

	s := new(Scraper)
	s.Init("TEST_SYSTEM", false, "")
	s.servers = []string{primary.URL, "https://api.s5a.eu"}
	s.activeServer = 1
	s.user, s.password = "user", "password"
	s.lastPrimaryCheck = time.Now()
	s.setServerURLsFromCurrent()

	s.MaybeReturnToPrimary()
	if s.activeServer != 1 || requests != 0 {
		t.Fatalf("primary was probed before two minutes: active=%d requests=%d", s.activeServer, requests)
	}

	s.lastPrimaryCheck = time.Now().Add(-primaryProbeInterval)
	s.MaybeReturnToPrimary()
	if s.activeServer != 0 {
		t.Fatalf("active server = %d, want primary (0) after successful probe", s.activeServer)
	}
	if requests < 2 {
		t.Fatalf("primary probe made %d requests, want GET and POST", requests)
	}
}

func TestFilterPendingValuesWaitsForREGConfirmation(t *testing.T) {
 s := new(Scraper)
 params := models.ParamsMap{"Z19_FORCING": models.Attributes{EntityType: "select"}}
 s.setPendingCommand("Z19_FORCING", "3")
 var stale Response
 if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"0"}]}`), &stale); err != nil { t.Fatal(err) }
 if got := s.FilterPendingValues(stale, "SYS", params); len(got) != 0 { t.Fatalf("stale REG state was published: %#v", got) }
 if _, ok := s.pendingCommands["Z19_FORCING"]; !ok { t.Fatal("pending command was cleared before confirmation") }
 var confirmed Response
 if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"3"}]}`), &confirmed); err != nil { t.Fatal(err) }
 got := s.FilterPendingValues(confirmed, "SYS", params)
 if len(got) != 1 || got[0].Message != "3" { t.Fatalf("confirmed REG state not published: %#v", got) }
 if _, ok := s.pendingCommands["Z19_FORCING"]; ok { t.Fatal("pending command was not cleared after REG confirmation") }
}

func TestFilterPendingValuesExpiresAfterTimeout(t *testing.T) {
 s := new(Scraper)
 params := models.ParamsMap{"Z19_FORCING": models.Attributes{EntityType: "select"}}
 s.setPendingCommand("Z19_FORCING", "3")
 s.pendingMu.Lock()
 p := s.pendingCommands["Z19_FORCING"]; p.issuedAt = time.Now().Add(-3 * time.Minute); s.pendingCommands["Z19_FORCING"] = p
 s.pendingMu.Unlock()
 var actual Response
 if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"0"}]}`), &actual); err != nil { t.Fatal(err) }
 got := s.FilterPendingValues(actual, "SYS", params)
 if len(got) != 1 || got[0].Message != "0" { t.Fatalf("actual REG state not published after timeout: %#v", got) }
 if _, ok := s.pendingCommands["Z19_FORCING"]; ok { t.Fatal("expired pending command was not cleared") }
}
