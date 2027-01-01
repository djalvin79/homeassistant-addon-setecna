package homeassistant

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func climateMessagesByZone(t *testing.T, messages interface{}) map[int]string {
	t.Helper()
	// Keep assertions on the public MQTT message shape without depending on
	// implementation details of the message-building loop.
	type mqttMessage struct {
		Topic   string
		Message string
	}
	var out map[int]string
	_ = out
	return nil
}

func TestCreateClimatesRequiresVisibleZoneAndConnectedSensor(t *testing.T) {
	from := map[string]string{
		"GLOBAL_SEASON": "0",
		// Configured temperature-only zone.
		"Z2_DESCR": "195", "Z2_SENSOR_CHN": "257", "Z2_TEMP": "215", "Z2_RH": "32769",
		// Hidden zone with no sensor channel.
		"Z28_DESCR": "0", "Z28_SENSOR_CHN": "0", "Z28_TEMP": "32769", "Z28_RH": "32769",
		// Hidden zone with a stale channel and stale-looking sensor values.
		"Z32_DESCR": "0", "Z32_SENSOR_CHN": "2058", "Z32_TEMP": "269", "Z32_RH": "32769",
		// Visible descriptor but no connected sensors.
		"Z3_DESCR": "196", "Z3_SENSOR_CHN": "258", "Z3_TEMP": "32769", "Z3_RH": "32769",
		// Configured humidity-only zone; zero is a valid RH measurement.
		"Z4_DESCR": "197", "Z4_SENSOR_CHN": "259", "Z4_TEMP": "32769", "Z4_RH": "0",
	}

	msgs := CreateClimates(from, "station")
	if len(msgs) != 32 {
		t.Fatalf("CreateClimates returned %d messages; want one config/tombstone for each of 32 zones", len(msgs))
	}

	byZone := make(map[int]string, len(msgs))
	for _, msg := range msgs {
		const prefix = "homeassistant/climate/station_zone_"
		if !strings.HasPrefix(msg.Topic, prefix) || !strings.HasSuffix(msg.Topic, "/config") {
			t.Fatalf("unexpected climate discovery topic %q", msg.Topic)
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(msg.Topic, prefix), "/config")
		zone, err := strconv.Atoi(raw)
		if err != nil {
			t.Fatalf("invalid zone in topic %q: %v", msg.Topic, err)
		}
		if _, exists := byZone[zone]; exists {
			t.Fatalf("duplicate climate message for zone %d", zone)
		}
		if !msg.Retain {
			t.Errorf("zone %d discovery message is not retained", zone)
		}
		byZone[zone] = msg.Message
	}

	if byZone[2] == "" {
		t.Fatal("configured zone 2 should publish a climate")
	}
	var temperatureOnly map[string]interface{}
	if err := json.Unmarshal([]byte(byZone[2]), &temperatureOnly); err != nil {
		t.Fatalf("zone 2 climate is not valid JSON: %v", err)
	}
	if _, hasHumidity := temperatureOnly["current_humidity_topic"]; hasHumidity {
		t.Error("temperature-only zone 2 unexpectedly created a humidity climate")
	}

	if byZone[4] == "" {
		t.Fatal("configured zone 4 with RH=0 should publish a climate")
	}
	var humidity map[string]interface{}
	if err := json.Unmarshal([]byte(byZone[4]), &humidity); err != nil {
		t.Fatalf("zone 4 climate is not valid JSON: %v", err)
	}
	if _, hasHumidity := humidity["current_humidity_topic"]; !hasHumidity {
		t.Error("zone 4 with a valid RH sensor should create a humidity climate")
	}

	for _, zone := range []int{28, 32, 3} {
		if byZone[zone] != "" {
			t.Errorf("zone %d must publish an empty retained tombstone, got %q", zone, byZone[zone])
		}
	}
}

func TestRemoveClimatesClearsAllThirtyTwoDiscoveryTopics(t *testing.T) {
	msgs := RemoveClimates(map[string]string{
		"Z2_SENSOR_CHN": "257",
		// No current channel for zone 32: its old retained climate must still clear.
	}, "station")
	if len(msgs) != 32 {
		t.Fatalf("RemoveClimates returned %d messages; want 32", len(msgs))
	}
	for i, msg := range msgs {
		wantTopic := climateConfigTopic("station", i+1)
		if msg.Topic != wantTopic {
			t.Errorf("message %d topic = %q; want %q", i, msg.Topic, wantTopic)
		}
		if msg.Message != "" || !msg.Retain {
			t.Errorf("message %d must be an empty retained tombstone: %+v", i, msg)
		}
	}
}
