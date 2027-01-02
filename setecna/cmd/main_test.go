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
		{"D2_OUTPUT_RENEW", "fan_2_renew"},
		{"D3_OUTPUT_DEUM", "fan_3_deum"},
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


func TestFanOperatingEntitiesHaveIndependentVisibilityGroups(t *testing.T) {
	for _, tc := range []struct{ id, want string }{
		{"D1_OUTPUT_RENEW", "fan_1_renew"},
		{"D1_OUTPUT_DEUM", "fan_1_deum"},
		{"D1_OUTPUT_INTG", "fan_1_intg"},
		{"D1_OUTPUT_VALV", "fan_1_valv"},
		{"D2_BOOST_ACTIVE", "fan_2_boost_active"},
		{"D2_BOOST_REMAINING", "fan_2_boost_remaining"},
		{"D8_SPEED_BOOST", "fan_8"},
	} {
		if got := entityGroupFor(tc.id); got != tc.want {
			t.Errorf("entityGroupFor(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
	attr := models.Attributes{EntityType: "binary_sensor"}
	groups := map[string]bool{"dehumidifier": true, "fan_1": true, "fan_1_renew": false}
	if entityGroupEnabled("D1_OUTPUT_RENEW", attr, groups) {
		t.Error("Fan 1 renewal sensor remained enabled after its individual filter was disabled")
	}
	groups["fan_1_renew"] = true
	if !entityGroupEnabled("D1_OUTPUT_RENEW", attr, groups) {
		t.Error("Fan 1 renewal sensor should be enabled when its individual filter is enabled")
	}
	groups["fan_1"] = false
	if entityGroupEnabled("D1_OUTPUT_RENEW", attr, groups) {
		t.Error("Fan 1 master filter should disable the renewal sensor")
	}
}
