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

func TestFilterPendingValuesLatestCommandWins(t *testing.T) {
	s := new(Scraper)
	params := models.ParamsMap{"Z19_FORCING": models.Attributes{EntityType: "select"}}

	comfortGeneration := s.setPendingCommand("Z19_FORCING", "3", "select")
	if !s.markPendingCommandSent("Z19_FORCING", comfortGeneration) {
		t.Fatal("comfort command should be marked as sent")
	}

	// Automatic is selected before the REG confirms Comfort. It must replace
	// the target, and a late Comfort value must not confirm or overwrite it.
	autoGeneration := s.setPendingCommand("Z19_FORCING", "0", "select")
	if autoGeneration == comfortGeneration {
		t.Fatal("successive commands must have distinct generations")
	}
	var lateComfort Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"3"}]}`), &lateComfort); err != nil {
		t.Fatal(err)
	}
	if got := s.FilterPendingValues(lateComfort, "SYS", params); len(got) != 0 {
		t.Fatalf("late Comfort state was published while Automatic is pending: %#v", got)
	}
	if !s.isPendingCommandCurrent("Z19_FORCING", autoGeneration) {
		t.Fatal("late Comfort state cleared the newer Automatic command")
	}

	if !s.markPendingCommandSent("Z19_FORCING", autoGeneration) {
		t.Fatal("Automatic command should be marked as sent")
	}
	var confirmedAuto Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"0"}]}`), &confirmedAuto); err != nil {
		t.Fatal(err)
	}
	confirmedAuto.fetchSequence = 1
	got := s.FilterPendingValues(confirmedAuto, "SYS", params)
	if len(got) != 2 || got[0].Message != "0" || got[1].Message != "Confirmed" {
		t.Fatalf("Automatic confirmation/state status not published: %#v", got)
	}
	if _, ok := s.pendingCommands["Z19_FORCING"]; ok {
		t.Fatal("pending Automatic command was not cleared after REG confirmation")
	}
}

func TestPendingCommandCannotBeClearedByOlderRequest(t *testing.T) {
	s := new(Scraper)
	oldGeneration := s.setPendingCommand("Z19_FORCING", "3", "select")
	newGeneration := s.setPendingCommand("Z19_FORCING", "0", "select")
	if s.clearPendingCommand("Z19_FORCING", oldGeneration) {
		t.Fatal("older request unexpectedly cleared the newer pending command")
	}
	if !s.isPendingCommandCurrent("Z19_FORCING", newGeneration) {
		t.Fatal("newer pending command was lost")
	}
}

func TestFilterPendingValuesWaitsUntilHTTPRequestIsSent(t *testing.T) {
	s := new(Scraper)
	params := models.ParamsMap{"Z19_FORCING": models.Attributes{EntityType: "select"}}
	generation := s.setPendingCommand("Z19_FORCING", "0", "select")

	// An existing REG value equal to the requested target is not confirmation
	// until the corresponding HTTP write has completed.
	var stale Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"0"}]}`), &stale); err != nil {
		t.Fatal(err)
	}
	if got := s.FilterPendingValues(stale, "SYS", params); len(got) != 0 {
		t.Fatalf("pre-request REG value was incorrectly published as confirmation: %#v", got)
	}
	if !s.markPendingCommandSent("Z19_FORCING", generation) {
		t.Fatal("command should be marked as sent")
	}
	if got := s.FilterPendingValues(stale, "SYS", params); len(got) != 0 {
		t.Fatalf("response started before the command was sent was accepted: %#v", got)
	}
	stale.fetchSequence = 1
	got := s.FilterPendingValues(stale, "SYS", params)
	if len(got) != 2 || got[0].Message != "0" || got[1].Message != "Confirmed" {
		t.Fatalf("fresh post-request REG confirmation not published: %#v", got)
	}
}

func TestFilterPendingValuesExpiresAfterTimeout(t *testing.T) {
	s := new(Scraper)
	params := models.ParamsMap{"Z19_FORCING": models.Attributes{EntityType: "select"}}
	generation := s.setPendingCommand("Z19_FORCING", "3", "select")
	if !s.markPendingCommandSent("Z19_FORCING", generation) {
		t.Fatal("command should be marked as sent")
	}
	s.pendingMu.Lock()
	p := s.pendingCommands["Z19_FORCING"]
	p.issuedAt = time.Now().Add(-3 * time.Minute)
	s.pendingCommands["Z19_FORCING"] = p
	s.pendingMu.Unlock()

	var actual Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z19_FORCING","V":"0"}]}`), &actual); err != nil {
		t.Fatal(err)
	}
	actual.fetchSequence = 1
	got := s.FilterPendingValues(actual, "SYS", params)
	if len(got) != 2 || got[0].Message != "0" || got[1].Message != "Timed out" {
		t.Fatalf("actual REG state and timeout status not published: %#v", got)
	}
	if _, ok := s.pendingCommands["Z19_FORCING"]; ok {
		t.Fatal("expired pending command was not cleared")
	}
}


func TestCommandStateMessagePublishesRequestedRawValueToExistingEntityTopic(t *testing.T) {
	got := commandStateMessage("SYS", "number", "Z7_SET_RH", "625")
	if got.Topic != "homeassistant/number/SYS_Z7_SET_RH" {
		t.Fatalf("state topic = %q", got.Topic)
	}
	if got.Message != "625" || !got.Retain {
		t.Fatalf("optimistic state payload/retain = %#v", got)
	}
}


func TestFilterPendingValuesConfirmsGenericNumericSetpoint(t *testing.T) {
	s := new(Scraper)
	params := models.ParamsMap{"Z7_SET_RH": models.Attributes{EntityType: "number"}}
	var initial Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z7_SET_RH","V":"500"}]}`), &initial); err != nil {
		t.Fatal(err)
	}
	s.FilterPendingValues(initial, "SYS", params) // cache last REG-confirmed value

	generation := s.setPendingCommand("Z7_SET_RH", "625", "number")
	if !s.markPendingCommandSent("Z7_SET_RH", generation) {
		t.Fatal("setpoint command should be marked as sent")
	}

	var stale Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z7_SET_RH","V":"500"}]}`), &stale); err != nil {
		t.Fatal(err)
	}
	if got := s.FilterPendingValues(stale, "SYS", params); len(got) != 0 {
		t.Fatalf("stale setpoint readback was published: %#v", got)
	}

	var confirmed Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"Z7_SET_RH","V":"625"}]}`), &confirmed); err != nil {
		t.Fatal(err)
	}
	confirmed.fetchSequence = 1
	got := s.FilterPendingValues(confirmed, "SYS", params)
	if len(got) != 1 || got[0].Topic != "homeassistant/number/SYS_Z7_SET_RH" || got[0].Message != "625" {
		t.Fatalf("confirmed numeric setpoint was not published: %#v", got)
	}
}

func TestPendingTimeoutRestoresLastKnownValueWhenREGDeltaOmitsParameter(t *testing.T) {
	s := new(Scraper)
	params := models.ParamsMap{"MT7_FORCING": models.Attributes{EntityType: "select"}}
	var initial Response
	if err := json.Unmarshal([]byte(`{"Data":[{"Id":"MT7_FORCING","V":"0"}]}`), &initial); err != nil {
		t.Fatal(err)
	}
	s.FilterPendingValues(initial, "SYS", params)

	generation := s.setPendingCommand("MT7_FORCING", "3", "select")
	if !s.markPendingCommandSent("MT7_FORCING", generation) {
		t.Fatal("calendar command should be marked as sent")
	}
	s.pendingMu.Lock()
	pending := s.pendingCommands["MT7_FORCING"]
	pending.issuedAt = time.Now().Add(-3 * time.Minute)
	s.pendingCommands["MT7_FORCING"] = pending
	s.pendingMu.Unlock()

	var emptyDelta Response
	emptyDelta.fetchSequence = 1
	got := s.FilterPendingValues(emptyDelta, "SYS", params)
	if len(got) != 2 {
		t.Fatalf("expected restored state and timeout diagnostic, got: %#v", got)
	}
	if got[0].Topic != "homeassistant/select/SYS_MT7_FORCING" || got[0].Message != "0" || !got[0].Retain {
		t.Fatalf("last REG-confirmed calendar value was not restored: %#v", got[0])
	}
	if got[1].Topic != "homeassistant/sensor/SYS_MT7_FORCING_STATUS" || got[1].Message != "Timed out" || !got[1].Retain {
		t.Fatalf("timeout diagnostic was not published: %#v", got[1])
	}
}


func TestCommandStatusMessageUsesPerSelectDiagnosticTopic(t *testing.T) {
	got := commandStatusMessage("SYS", "MT7_FORCING", "Updating...")
	if got.Topic != "homeassistant/sensor/SYS_MT7_FORCING_STATUS" || got.Message != "Updating..." || !got.Retain {
		t.Fatalf("unexpected select status message: %#v", got)
	}
}

func TestWritableSelectGetsDedicatedDiagnosticStatusEntity(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR": "218", "_XFREEDESC27": "Ricircolo",
		"Z19_ZONE_XREF": "1", "Z19_SENSOR_CHN": "0", "Z19_FORCING": "0",
		"MT7_DESCR": "218", "MT7_FORCING": "0",
	}
	params := models.ParamsMap{}
	params.AddEnabledParams(from, false)
	for _, id := range []string{"Z19_FORCING", "MT7_FORCING"} {
		if attr, ok := params[id]; !ok || attr.EntityType != "select" {
			t.Fatalf("%s not exposed as select", id)
		}
		if attr, ok := params[id+"_STATUS"]; !ok || attr.EntityType != "sensor" || attr.EntityCategory != "diagnostic" {
			t.Fatalf("%s status diagnostic sensor missing or invalid: %#v", id, attr)
		}
	}
}


func TestGetUpdatedValuesDerivesFanBoostActiveFromMainout(t *testing.T) {
	params := models.ParamsMap{
		"D2_BOOST_ACTIVE": {EntityType: "binary_sensor"},
		"D2_BOOST_REMAINING": {EntityType: "sensor"},
	}
	response := Response{}
	response.Data = append(response.Data,
		struct {
			ID string `json:"Id"`
			V  FlexString `json:"V"`
		}{ID: "D2_MAINOUT", V: "192"},
		struct {
			ID string `json:"Id"`
			V  FlexString `json:"V"`
		}{ID: "D2_DPLIMIT", V: "5"},
	)
	msgs := response.GetUpdatedValues("TEST_SYSTEM", params)
	states := map[string]string{}
	for _, msg := range msgs {
		states[msg.Topic] = msg.Message
	}
	if got := states["homeassistant/binary_sensor/TEST_SYSTEM_D2_BOOST_ACTIVE"]; got != "on" {
		t.Errorf("Boost active state = %q, want on", got)
	}
	if got := states["homeassistant/sensor/TEST_SYSTEM_D2_BOOST_REMAINING"]; got != "5" {
		t.Errorf("Boost remaining = %q, want 5", got)
	}
	response.Data[0].V = "160"
	msgs = response.GetUpdatedValues("TEST_SYSTEM", params)
	for _, msg := range msgs {
		if msg.Topic == "homeassistant/binary_sensor/TEST_SYSTEM_D2_BOOST_ACTIVE" && msg.Message != "off" {
			t.Errorf("normal MAINOUT state = %q, want off", msg.Message)
		}
	}
}
