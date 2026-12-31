package models

import "testing"

func TestPumpOnlyZone19ComfortSwitch(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR":       "218",
		"Z19_SENSOR_CHN": "0",
		"Z19_FORCING":    "0",
	}

	params := make(ParamsMap)
	params.AddEnabledParams(from, false)

	attr, ok := params["Z19_FORCE_COMFORT"]
	if !ok {
		t.Fatal("pump-only zone 19 should expose its comfort switch")
	}
	if attr.EntityType != "switch" {
		t.Fatalf("entity type = %q, want switch", attr.EntityType)
	}
	if _, ok := params["Z19_TEMP"]; ok {
		t.Fatal("pump-only zone 19 must not create a temperature entity")
	}
	if _, ok := params["Z19_FORCING"]; ok {
		t.Fatal("pump-only zone 19 should not create a duplicate select entity")
	}

	entity := new(Switch)
	entity.Init("TEST_SYSTEM", "Z19_FORCE_COMFORT", attr)
	if got, want := entity.CommandTopic, "homeassistant/select/TEST_SYSTEM_Z19_FORCING/set"; got != want {
		t.Fatalf("command topic = %q, want %q", got, want)
	}
	if got, want := entity.StateTopic, "homeassistant/switch/TEST_SYSTEM_Z19_FORCE_COMFORT"; got != want {
		t.Fatalf("state topic = %q, want %q", got, want)
	}
	if got, want := entity.UniqueID, "TEST_SYSTEM_Z19_FORCE_COMFORT"; got != want {
		t.Fatalf("unique ID = %q, want %q", got, want)
	}
	if entity.CommandTemplate != "{% if value == \"ON\" %}3{% else %}0{% endif %}" {
		t.Fatalf("unexpected command template: %q", entity.CommandTemplate)
	}
	if entity.ValueTemplate != "{% if value | int == 3 %}ON{% else %}OFF{% endif %}" {
		t.Fatalf("unexpected value template: %q", entity.ValueTemplate)
	}
}

func TestPumpOnlyZone19SwitchCleanupInReadOnlyMode(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR":    "218",
		"Z19_FORCING": "0",
	}
	params := make(ParamsMap)
	params.AddDisabledParams(from, true)
	if attr, ok := params["Z19_FORCE_COMFORT"]; !ok || attr.EntityType != "switch" {
		t.Fatal("read-only cleanup should include the zone 19 switch discovery topic")
	}

	enabled := make(ParamsMap)
	enabled.AddEnabledParams(from, true)
	if _, ok := enabled["Z19_FORCE_COMFORT"]; ok {
		t.Fatal("read-only mode must not create a writable zone 19 switch")
	}
}
