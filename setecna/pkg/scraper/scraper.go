package scraper

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ingordigia/homeassistant-addon-setecna/models"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/mqtt"
	broker "github.com/eclipse/paho.mqtt.golang"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

const (
	primaryBaseURL = "https://s5a.eu"
	apiBaseURL     = "https://api.s5a.eu"
	requestTimeout = 30 * time.Second
	retryInterval  = 10 * time.Second
	primaryProbeInterval = 2 * time.Minute
)

type htmlMeta struct {
	CsrfToken string `json:"csrf-token"`
}

func extract(resp io.Reader) *htmlMeta {
	z := html.NewTokenizer(resp)

	hm := new(htmlMeta)

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return hm
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data == `body` {
				return hm
			}
			if t.Data == "meta" {
				csrfToken, ok := extractMetaProperty(t, "csrf-token")
				if ok {
					hm.CsrfToken = csrfToken
				}
			}
		}
	}
}

func extractMetaProperty(t html.Token, prop string) (content string, ok bool) {
	for _, attr := range t.Attr {
		if attr.Key == "name" && attr.Val == prop {
			ok = true
		}

		if attr.Key == "content" {
			content = attr.Val
		}
	}

	return
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// describeBody returns a short, log-friendly hint of what a non-JSON reply is.
func describeBody(body []byte) string {
	text := string(body)
	if m := titleRe.FindStringSubmatch(text); m != nil {
		return "page title: " + strings.TrimSpace(m[1])
	}
	if len(text) > 120 {
		text = text[:120]
	}
	return "body starts with: " + strings.TrimSpace(text)
}

type FlexString string

func (fi *FlexString) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		return json.Unmarshal(b, (*string)(fi))
	}
	var i int
	if err := json.Unmarshal(b, &i); err != nil {
		return err
	}
	s := strconv.Itoa(i)
	*fi = FlexString(s)
	return nil
}

type Response struct {
	Status        string `json:"Status"`
	Timestamp     string `json:"Timestamp"`
	Latest        string `json:"Latest"`
	Rows          int    `json:"Rows"`
	fetchSequence uint64
	Data          []struct {
		ID string     `json:"Id"`
		V  FlexString `json:"V"`
	} `json:"Data"`
}

func (r *Response) GetUpdatedValues(systemID string, params models.ParamsMap) (msgs []mqtt.Message) {
	var message mqtt.Message
	for _, sensor := range r.Data {
		// MAINOUT is the REG's current operating-mode code. For each mapped
		// fan, 192 means Boost; all other values mean normal/automatic mode.
		// Publish the derived binary sensor without exposing MAINOUT itself.
		if strings.HasSuffix(sensor.ID, "_MAINOUT") {
			boostID := strings.TrimSuffix(sensor.ID, "_MAINOUT") + "_BOOST_ACTIVE"
			if _, ok := params[boostID]; ok {
				state := "off"
				if string(sensor.V) == "192" {
					state = "on"
				}
				msgs = append(msgs, mqtt.Message{
					Topic:   "homeassistant/binary_sensor/" + systemID + "_" + boostID,
					Message: state,
					Qos:     0,
					Retain:  true,
				})
			}
		}
		if strings.HasSuffix(sensor.ID, "_DPLIMIT") {
			remainingID := strings.TrimSuffix(sensor.ID, "_DPLIMIT") + "_BOOST_REMAINING"
			if _, ok := params[remainingID]; ok {
				msgs = append(msgs, mqtt.Message{
					Topic:   "homeassistant/sensor/" + systemID + "_" + remainingID,
					Message: string(sensor.V),
					Qos:     0,
					Retain:  true,
				})
			}
		}
		if _, ok := params[sensor.ID]; ok {
			if sensor.ID == "LAST_UPDATE" {
				if sensor.V != "" {
					date, err := time.Parse("2006-01-02 15:04:05.999999-07", string(sensor.V))
					if err != nil {
						log.Println(err, ", ignoring")
						continue
					} else {
						message = mqtt.Message{
							Topic:   "homeassistant/sensor/" + systemID + "_LAST_UPDATE",
							Message: date.Format(time.RFC3339),
							Qos:     0,
							Retain:  true,
						}
					}
				} else {
					continue
				}
			} else {
				message = mqtt.Message{
					Topic:   "homeassistant/" + params[sensor.ID].EntityType + "/" + systemID + "_" + sensor.ID,
					Message: string(sensor.V),
					Qos:     0,
					Retain:  true,
				}
			}
			msgs = append(msgs, message)
		}
	}
	return msgs
}

type pendingCommand struct {
	value                string
	entityType           string
	issuedAt             time.Time
	generation           uint64
	minimumFetchSequence uint64
	ready                bool
}

type commandRequest struct {
	key        string
	value      string
	entityType string
	generation uint64
	publish    func(mqtt.Message)
}

type Scraper struct {
	client          *http.Client
	user            string
	password        string
	loginURL        string
	fetchUpdatesURL string
	askRefreshURL   string
	pushUpdatesURL  string
	lastFetch       string
	debugDump       bool
	dumped          bool
	servers         []string
	systemID        string
	activeServer    int
	lastPrimaryCheck time.Time
	pendingMu       sync.Mutex
	pendingCommands map[string]pendingCommand
	lastKnownValues map[string]string
	nextGeneration  uint64
	fetchSequence   uint64
	commandQueue    chan commandRequest
}

func (s *Scraper) push(key string, value string) (err error) {
	fullURL := s.pushUpdatesURL + "&p0=" + key + "&nb0=" + value
	u, err := url.Parse(fullURL)
	if err != nil {
		log.Println("Unable to send command to the Setecna servers:", err)
		return err
	}

	resp, err := s.client.Get(u.String())
	if err != nil {
		// A network error must not stop the add-on: log it and carry on
		log.Println("Unable to send command to the Setecna servers:", err)
		return err
	}

	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Setecna command %s=%s returned HTTP %d: %s", key, value, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (s *Scraper) Init(systemID string, debugDump bool, additionalServers string) {
	// Create Cookie Jar
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		log.Fatal(err)
	}

	// Create client
	c := &http.Client{
		Jar:     jar,
		Timeout: requestTimeout,
	}
	s.client = c
	s.debugDump = debugDump
	s.systemID = systemID
	s.servers = []string{primaryBaseURL, apiBaseURL}
	for _, raw := range strings.FieldsFunc(additionalServers, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		server := normalizeServerURL(raw)
		if server == "" {
			log.Printf("[config] ignoring invalid additional Setecna server URL %q", strings.TrimSpace(raw))
			continue
		}
		duplicate := false
		for _, existing := range s.servers {
			if existing == server { duplicate = true; break }
		}
		if !duplicate { s.servers = append(s.servers, server) }
	}
	s.activeServer = 0
	s.setServerURLs(systemID)
	s.commandQueue = make(chan commandRequest, 64)
	go s.runCommandQueue()
}

func normalizeServerURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" { return "" }
	if !strings.Contains(raw, "://") { raw = "https://" + raw }
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.TrimRight(u.String(), "/")
}

func (s *Scraper) setServerURLs(systemID string) {
	base := s.servers[s.activeServer]
	s.loginURL = base + "/login"
	s.fetchUpdatesURL = base + "/station/" + systemID + "/getres?timestamp="
	s.askRefreshURL = base + "/station/" + systemID + "/askrefresh?connrq=1"
	s.pushUpdatesURL = base + "/station/" + systemID + "/putmprop?statid=" + systemID + "&userid=guest&pcount=1"
}

func (s *Scraper) loginAt(base string, client *http.Client, user, password string) error {
	loginURL := strings.TrimRight(base, "/") + "/login"
	resp, err := client.Get(loginURL)
	if err != nil { return err }
	meta := extract(resp.Body)
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return fmt.Errorf("login page returned HTTP %d", resp.StatusCode)
	}
	if meta.CsrfToken == "" {
		return fmt.Errorf("login page did not contain a CSRF token")
	}
	data := url.Values{}
	data.Set("_token", meta.CsrfToken)
	data.Set("email", user)
	data.Set("password", password)
	postResp, err := client.PostForm(loginURL, data)
	if err != nil { return err }
	defer postResp.Body.Close()
	if postResp.StatusCode < 200 || postResp.StatusCode >= 400 {
		return fmt.Errorf("login submission returned HTTP %d", postResp.StatusCode)
	}
	return nil
}

func (s *Scraper) Login(user, password string) error {
	s.user, s.password = user, password
	failedIndex := s.activeServer
	failedServer := s.servers[failedIndex]
	if err := s.loginAt(failedServer, s.client, user, password); err != nil {
		// Move to the next configured endpoint after this single failed login.
		// The caller waits retryInterval before attempting the new endpoint.
		if len(s.servers) > 1 {
			s.activeServer = (s.activeServer + 1) % len(s.servers)
			s.setServerURLsFromCurrent()
			s.lastFetch = ""
			if failedIndex == 0 {
				// Start the two-minute primary-probe cadence when we leave it.
				s.lastPrimaryCheck = time.Now()
			}
			log.Printf("[failover] login failed on %s; switching to %s (retry in %s)",
				failedServer, s.servers[s.activeServer], retryInterval)
		}
		return err
	}
	return nil
}

// setServerURLsFromCurrent preserves the station-specific path components when
// the active host changes after initialization.
func (s *Scraper) setServerURLsFromCurrent() {
	s.setServerURLs(s.systemID)
}

// MaybeReturnToPrimary periodically tests the primary portal with an isolated
// cookie jar. A successful login atomically replaces the fallback session.
func (s *Scraper) MaybeReturnToPrimary() {
	if s.activeServer == 0 || time.Since(s.lastPrimaryCheck) < primaryProbeInterval { return }
	s.lastPrimaryCheck = time.Now()
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil { log.Printf("[failover] cannot create primary probe cookie jar: %v", err); return }
	probe := &http.Client{Jar: jar, Timeout: requestTimeout}
	if err := s.loginAt(s.servers[0], probe, s.user, s.password); err != nil {
		log.Printf("[failover] primary server %s is still unavailable: %v", s.servers[0], err)
		return
	}
	s.client = probe
	s.activeServer = 0
	s.setServerURLsFromCurrent()
	s.lastFetch = ""
	log.Printf("[failover] primary server %s recovered; switched back", s.servers[0])
}

// Relogin discards the (expired) session cookies and logs in again with the
// credentials given at the first login. The next Fetch asks for the full list.
func (s *Scraper) Relogin() error {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return err
	}
	s.client.Jar = jar
	s.lastFetch = ""
	return s.Login(s.user, s.password)
}

func (s *Scraper) AskRefresh() error {
	u, err := url.Parse(s.askRefreshURL)
	if err != nil {
		return err
	}

	resp, err := s.client.Get(u.String())
	if err != nil {
		return err
	}

	defer resp.Body.Close()
	return nil
}

// func (s *Scraper) Fetch(oldtimestamp string) (Response, string, string) {

// 	var requestURL, newTimestamp, lastUpdate string

// 	if oldtimestamp != "" {
// 		requestURL = s.fetchUpdatesURL + url.QueryEscape(oldtimestamp)
// 	} else {
// 		requestURL = s.fetchUpdatesURL
// 	}

// 	u, err := url.Parse(requestURL)
// 	if err != nil {
// 		log.Fatal(err)
// 	}

// 	resp, err := s.client.Get(u.String())
// 	if err != nil {
// 		log.Fatal(err)
// 	}

// 	defer resp.Body.Close()

// 	body, err := io.ReadAll(resp.Body)
// 	if err != nil {
// 		log.Fatalln(err)
// 	}
// 	var result Response
// 	if err := json.Unmarshal(body, &result); err != nil {
// 		fmt.Println("Can not unmarshal JSON", err)
// 	}

// 	fmt.Println("Fetch Response: ", result)
// 	newTimestamp = result.Timestamp
// 	lastUpdate = result.Latest

// 	return result, newTimestamp, lastUpdate
// }

func (s *Scraper) Fetch() (Response, error) {
	// Mark the request's start, not its completion: a response already in flight
	// when a command is sent must never count as confirmation for that command.
	s.pendingMu.Lock()
	s.fetchSequence++
	fetchSequence := s.fetchSequence
	s.pendingMu.Unlock()

	var requestURL string

	// A fetch with no timestamp returns the FULL parameter list; subsequent
	// fetches only return deltas. We dump the first full response for debugging.
	isFull := s.lastFetch == ""

	if s.lastFetch != "" {
		requestURL = s.fetchUpdatesURL + url.QueryEscape(s.lastFetch)
	} else {
		requestURL = s.fetchUpdatesURL
	}

	u, err := url.Parse(requestURL)
	if err != nil {
		return Response{}, err
	}

	resp, err := s.client.Get(u.String())
	if err != nil {
		return Response{}, err
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Response{}, err
	}

	// Opt-in one-shot debug dump of the raw, byte-exact getres payload so the
	// maintainer can catalog parameters the add-on does not yet map.
	if s.debugDump && isFull && !s.dumped {
		if werr := os.WriteFile("/share/setecna_getres_dump.json", body, 0644); werr != nil {
			log.Println("[debug] getres raw dump failed:", werr)
		} else {
			log.Printf("[debug] wrote raw getres dump (%d bytes) to /share/setecna_getres_dump.json", len(body))
			s.dumped = true
		}
	}

	var result Response
	if err := json.Unmarshal(body, &result); err != nil {
		log.Printf("Can not unmarshal JSON: %v (HTTP %d, %s, %s)", err, resp.StatusCode, resp.Request.URL.Path, describeBody(body))
		// Usually an HTML page: the session has expired. Report it so the
		// caller can log in again instead of silently stopping the updates.
		s.lastFetch = ""
		return Response{}, err
	}

	s.lastFetch = result.Timestamp
	result.fetchSequence = fetchSequence

	result.Data = append(result.Data, struct {
		ID string     "json:\"Id\""
		V  FlexString "json:\"V\""
	}{
		ID: "LAST_UPDATE",
		V:  FlexString(result.Latest),
	})

	return result, nil
}

func (s *Scraper) Change(systemID string, publish func(mqtt.Message)) broker.MessageHandler {
	return func(client broker.Client, msg broker.Message) {
		parts := strings.Split(msg.Topic(), "/")
		if len(parts) < 4 || parts[3] != "set" {
			log.Printf("[command] ignoring malformed MQTT command topic %q", msg.Topic())
			return
		}
		entityType := parts[1]
		keyWithSystem := parts[2]
		prefix := systemID + "_"
		if !strings.HasPrefix(keyWithSystem, prefix) {
			log.Printf("[command] received a message for another system, ignoring topic %q", msg.Topic())
			return
		}

		key := strings.TrimPrefix(keyWithSystem, prefix)
		value := string(msg.Payload())
		generation := s.setPendingCommand(key, value, entityType)
		log.Printf("[command] queued %s=%s (generation %d)", key, value, generation)

		// Optimistically update the entity's state topic so Home Assistant reflects
		// the user's latest request immediately. FilterPendingValues suppresses
		// stale REG readbacks until this exact raw value is confirmed.
		if publish != nil {
			publish(commandStateMessage(systemID, entityType, key, value))
		}
		if entityType == "select" && publish != nil {
			publish(commandStatusMessage(systemID, key, "Updating..."))
		}

		request := commandRequest{key: key, value: value, entityType: entityType, generation: generation, publish: publish}
		select {
		case s.commandQueue <- request:
		default:
			if s.clearPendingCommand(key, generation) {
				if publish != nil {
					if rollback, ok := s.lastKnownStateMessage(key, entityType, systemID); ok {
						publish(rollback)
					}
					if entityType == "select" {
						publish(commandStatusMessage(systemID, key, "Command failed"))
					}
				}
			}
			log.Printf("[command] queue full; could not enqueue %s=%s", key, value)
		}
	}
}

// commandStateMessage publishes the raw REG value on the entity's existing state topic.
// The payload is already transformed by Home Assistant's command_template.
func commandStateMessage(systemID, entityType, key, value string) mqtt.Message {
	return mqtt.Message{
		Topic:   "homeassistant/" + entityType + "/" + systemID + "_" + key,
		Message: value,
		Qos:     0,
		Retain:  true,
	}
}

// commandStatusMessage publishes progress on the diagnostic sensor paired with a select.
func commandStatusMessage(systemID, key, status string) mqtt.Message {
	return mqtt.Message{
		Topic:   "homeassistant/sensor/" + systemID + "_" + key + "_STATUS",
		Message: status,
		Qos:     0,
		Retain:  true,
	}
}

func (s *Scraper) runCommandQueue() {
	for request := range s.commandQueue {
		if !s.isPendingCommandCurrent(request.key, request.generation) {
			log.Printf("[command] skipping superseded queued command %s=%s", request.key, request.value)
			continue
		}
		if err := s.push(request.key, request.value); err != nil {
			if s.clearPendingCommand(request.key, request.generation) {
				if request.publish != nil {
					if rollback, ok := s.lastKnownStateMessage(request.key, request.entityType, s.systemID); ok {
						request.publish(rollback)
					}
					if request.entityType == "select" {
						request.publish(commandStatusMessage(s.systemID, request.key, "Command failed"))
					}
				}
				log.Printf("[command] %s=%s HTTP request failed: %v", request.key, request.value, err)
			} else {
				log.Printf("[command] superseded request %s=%s failed after a newer command was queued: %v", request.key, request.value, err)
			}
			continue
		}
		if s.markPendingCommandSent(request.key, request.generation) {
			log.Printf("[command] %s=%s request sent; awaiting REG confirmation", request.key, request.value)
		} else {
			log.Printf("[command] %s=%s request sent but superseded by a newer command", request.key, request.value)
		}
	}
}

func (s *Scraper) setPendingCommand(key, value, entityType string) uint64 {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	if s.pendingCommands == nil {
		s.pendingCommands = make(map[string]pendingCommand)
	}
	s.nextGeneration++
	generation := s.nextGeneration
	s.pendingCommands[key] = pendingCommand{value: value, entityType: entityType, generation: generation}
	return generation
}

func (s *Scraper) isPendingCommandCurrent(key string, generation uint64) bool {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	p, ok := s.pendingCommands[key]
	return ok && p.generation == generation
}

func (s *Scraper) markPendingCommandSent(key string, generation uint64) bool {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	p, ok := s.pendingCommands[key]
	if !ok || p.generation != generation {
		return false
	}
	p.ready = true
	p.issuedAt = time.Now()
	p.minimumFetchSequence = s.fetchSequence + 1
	s.pendingCommands[key] = p
	return true
}

func (s *Scraper) lastKnownStateMessage(key, entityType, systemID string) (mqtt.Message, bool) {
	s.pendingMu.Lock()
	value, ok := s.lastKnownValues[key]
	s.pendingMu.Unlock()
	if !ok {
		return mqtt.Message{}, false
	}
	return commandStateMessage(systemID, entityType, key, value), true
}

func (s *Scraper) clearPendingCommand(key string, generation uint64) bool {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	if p, ok := s.pendingCommands[key]; ok && p.generation == generation {
		delete(s.pendingCommands, key)
		return true
	}
	return false
}

// FilterPendingValues confirms only against a REG response received after the latest HTTP write completed.
func (s *Scraper) FilterPendingValues(response Response, systemID string, params models.ParamsMap) []mqtt.Message {
	msgs := response.GetUpdatedValues(systemID, params)
	updated := make(map[string]string, len(response.Data))
	for _, item := range response.Data {
		updated[item.ID] = string(item.V)
	}

	s.pendingMu.Lock()
	if s.lastKnownValues == nil {
		s.lastKnownValues = make(map[string]string)
	}
	for key, value := range updated {
		s.lastKnownValues[key] = value
	}
	blocked := make(map[string]bool)
	for key, pending := range s.pendingCommands {
		actual, present := updated[key]
		if !pending.ready || response.fetchSequence < pending.minimumFetchSequence {
			if present {
				blocked[key] = true
			}
			continue
		}
		if present && actual == pending.value {
			delete(s.pendingCommands, key)
			log.Printf("[command] REG confirmed %s=%s", key, actual)
			if key == "Z19_FORCING" {
				if pending.entityType == "select" {
					msgs = append(msgs, commandStatusMessage(systemID, key, "Confirmed"))
				}
			}
			continue
		}
		if time.Since(pending.issuedAt) >= 2*time.Minute {
			delete(s.pendingCommands, key)
			if present {
				log.Printf("[command] confirmation timed out for %s=%s; actual REG value is %s", key, pending.value, actual)
			} else {
				log.Printf("[command] confirmation timed out for %s=%s; waiting for the next REG state update", key, pending.value)
			}
			if !present {
				if actual, ok := s.lastKnownValues[key]; ok {
					msgs = append(msgs, commandStateMessage(systemID, pending.entityType, key, actual))
				}
			}
			if pending.entityType == "select" {
				msgs = append(msgs, commandStatusMessage(systemID, key, "Timed out"))
			}
			continue
		}
		if present {
			blocked[key] = true
			log.Printf("[command] ignoring stale REG value for %s: got %s, awaiting %s", key, actual, pending.value)
		}
	}
	s.pendingMu.Unlock()

	if len(blocked) == 0 {
		return msgs
	}
	filtered := msgs[:0]
	for _, msg := range msgs {
		skip := false
		for key := range blocked {
			if strings.HasSuffix(msg.Topic, "_"+key) {
				skip = true
				break
			}
		}
		if !skip {
			filtered = append(filtered, msg)
		}
	}
	return filtered
}
