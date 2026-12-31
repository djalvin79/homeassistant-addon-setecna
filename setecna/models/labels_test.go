package models

import "testing"

func TestResolveExtendedFreeTextDescriptors(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR":    "218",
		"_XFREEDESC27": "Ricircolo",
		"Z1_DESCR":     "199",
		"_XFREEDESC8":  "Soggiorno PT",
		"MT8_DESCR":    "240",
		"_FREEDESC1":   "Sanitario",
	}
	tests := []struct {
		key, want string
	}{
		{"Z19_DESCR", "Ricircolo"},
		{"Z1_DESCR", "Soggiorno PT"},
		{"MT8_DESCR", "Sanitario"},
	}
	for _, tt := range tests {
		if got := LabelOr(from, tt.key, "fallback"); got != tt.want {
			t.Errorf("LabelOr(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

func TestSortableZoneAndCalendarNames(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR":    "218",
		"_XFREEDESC27": "Ricircolo",
		"MT7_DESCR":    "218",
	}
	if got, want := ZoneName(from, 19), "Zona 19 - Ricircolo"; got != want {
		t.Errorf("ZoneName = %q, want %q", got, want)
	}
	if got, want := ZoneName(from, 2), "Zona 02"; got != want {
		t.Errorf("ZoneName fallback = %q, want %q", got, want)
	}
	if got, want := CalendarName(from, 7), "Calendar 07 - Ricircolo"; got != want {
		t.Errorf("CalendarName = %q, want %q", got, want)
	}
}

func TestTechnicalZoneForcingSelector(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR": "218", "_XFREEDESC27": "Ricircolo",
		"Z19_ZONE_XREF": "1", "Z19_SENSOR_CHN": "0",
		"Z19_FORCING": "0",
		// A custom label alone must not make an unconfigured zone active.
		"Z10_DESCR": "218", "Z10_ZONE_XREF": "0", "Z10_SENSOR_CHN": "0",
		// Zone 28 has no descriptor or sensor and must remain absent.
		"Z28_DESCR": "0", "Z28_ZONE_XREF": "1", "Z28_SENSOR_CHN": "0",
		// Zone 32 has a sensor-channel value but no configured REG descriptor.
		"Z32_DESCR": "0", "Z32_ZONE_XREF": "1", "Z32_SENSOR_CHN": "2058",
		// A different sensorless zone with a valid descriptor/reference is generic
		// and must be exposed; no zone number is hard-coded in production logic.
		"Z30_DESCR": "218", "Z30_ZONE_XREF": "1", "Z30_SENSOR_CHN": "0",
	}
	params := ParamsMap{}
	params.AddEnabledParams(from, false)
	got, ok := params["Z19_FORCING"]
	if !ok {
		t.Fatal("technical zone 19 forcing selector was not exposed")
	}
	if got.EntityType != "select" {
		t.Fatalf("Z19_FORCING entity type = %q, want select", got.EntityType)
	}
	if got.Name != "Zona 19 - Ricircolo preset" {
		t.Errorf("Z19_FORCING name = %q", got.Name)
	}
	wantOptions := []string{"automatic", "forced off", "forced economy", "forced comfort"}
	if len(got.Options) != len(wantOptions) {
		t.Fatalf("options = %#v, want %#v", got.Options, wantOptions)
	}
	for i := range wantOptions {
		if got.Options[i] != wantOptions[i] {
			t.Errorf("option %d = %q, want %q", i, got.Options[i], wantOptions[i])
		}
	}
	if _, ok := params["Z19_TEMP"]; ok {
		t.Error("technical zone must not expose a fake temperature entity")
	}
	if _, ok := params["Z10_FORCING"]; ok {
		t.Error("zone without ZONE_XREF must not be exposed as a technical zone")
	}
	if _, ok := params["Z28_FORCING"]; ok {
		t.Error("zone without a valid REG descriptor must not be exposed")
	}
	if _, ok := params["Z32_FORCING"]; ok {
		t.Error("zone without a configured REG descriptor must not be exposed")
	}
	if _, ok := params["Z32_TEMP"]; ok {
		t.Error("zone without a valid REG descriptor must not expose measurements")
	}
	if got, ok := params["Z30_FORCING"]; !ok || got.EntityType != "select" {
		t.Error("configured sensorless zone 30 should expose the generic forcing selector")
	}

	readOnly := ParamsMap{}
	readOnly.AddEnabledParams(from, true)
	if got := readOnly["Z19_FORCING"]; got.EntityType != "sensor" {
		t.Errorf("read-only Z19_FORCING type = %q, want sensor", got.EntityType)
	}
}


func TestSelectStatusEntityIsGeneratedForEveryWritableSelect(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR": "218", "_XFREEDESC27": "Ricircolo",
		"Z19_ZONE_XREF": "1", "Z19_SENSOR_CHN": "0", "Z19_FORCING": "0",
	}
	params := ParamsMap{}
	params.AddEnabledParams(from, false)
	if attr, ok := params["Z19_FORCING_STATUS"]; !ok || attr.EntityType != "sensor" {
		t.Fatalf("Z19 select diagnostic status missing: %#v", attr)
	}
}
