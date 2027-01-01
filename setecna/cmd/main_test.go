package main

import (
	"testing"

	"github.com/Ingordigia/homeassistant-addon-setecna/models"
)

func TestEntityGroupForFanEntities(t *testing.T) {
	for _, tc := range []struct {
		id, want string
	}{
		{"D1_SPEED_LOW", "fan_1"},
		{"D2_OUTPUT_RENEW", "fan_2"},
		{"D3_OUTPUT_DEUM", "fan_3"},
		{"D8_SPEED_COMFORT", "fan_8"},
	} {
		if got := entityGroupFor(tc.id); got != tc.want {
			t.Errorf("entityGroupFor(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestEntityGroupEnabledHonorsFanAndVMCMaster(t *testing.T) {
	attr := models.Attributes{EntityType: "sensor"}
	groups := map[string]bool{
		"diagnostics": true,
		"dehumidifier": true,
		"fan_1": true,
		"fan_2": false,
	}
	if !entityGroupEnabled("D1_SPEED_LOW", attr, groups) {
		t.Error("enabled Fan 1 entity was unexpectedly hidden")
	}
	if entityGroupEnabled("D2_SPEED_LOW", attr, groups) {
		t.Error("disabled Fan 2 entity remained enabled")
	}
	groups["dehumidifier"] = false
	if entityGroupEnabled("D1_SPEED_LOW", attr, groups) {
		t.Error("VMC master switch did not disable Fan 1")
	}
}

func TestEntityGroupForCandidateTechnicalFamilies(t *testing.T) {
	for _, tc := range []struct {
		id, want string
	}{
		{"ALARM_A", "alarm_bitmask_a"},
		{"ALARM_B", "alarm_bitmask_b"},
		{"ALARM_C", "alarm_bitmask_c"},
		{"Z11_LINKED", "zone_technical"},
		{"Z11_SENSOR_CHN", "zone_technical"},
		{"Z11_TEMP_OFFSET", "zone_technical"},
		{"PDC_PRIORITY", "pdc_priority"},
		{"PDC_ACS_PRIORITY", "pdc_acs_priority"},
		{"GRP_MIX_P1_MODE", "group_modes"},
		{"DOT_RELEASE", "dot_release"},
		{"EM1_ACCHI", "energy_high_words"},
		{"EM4_ACC2HI", "energy_high_words"},
		{"MT2_XREF", "calendar_reference"},
		{"S1_PRIORITY", "pdc_priority"},
	} {
		if got := entityGroupFor(tc.id); got != tc.want {
			t.Errorf("entityGroupFor(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}
