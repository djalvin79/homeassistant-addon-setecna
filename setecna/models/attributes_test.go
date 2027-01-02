package models

import "testing"

func TestSensorlessZoneDoesNotExposeSetpointsOrHumidityDemand(t *testing.T) {
	from := map[string]string{
		"Z11_DESCR":      "1",
			"Z11_SENSOR_CHN": "1",
			"Z11_TEMP":       "32769",
			"Z11_RH":         "32769",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)

	for _, id := range []string{
		"Z11_ZONE_SET", "Z11_SET_CW", "Z11_SET_EW",
		"Z11_SET_CS", "Z11_SET_ES", "Z11_SET_RH", "Z11_DEUM",
	} {
		if _, ok := params[id]; ok {
			t.Errorf("sensorless zone unexpectedly exposes %s", id)
		}
	}
}

func TestZoneWithTemperatureSensorKeepsTemperatureSetpoints(t *testing.T) {
	from := map[string]string{
		"Z1_DESCR":      "1",
		"Z1_SENSOR_CHN": "1",
		"Z1_TEMP":       "215",
		"Z1_RH":         "32769",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)

	for _, id := range []string{"Z1_ZONE_SET", "Z1_SET_CW", "Z1_SET_EW", "Z1_SET_CS", "Z1_SET_ES"} {
		if _, ok := params[id]; !ok {
			t.Errorf("zone with temperature sensor is missing %s", id)
		}
	}
	if _, ok := params["Z1_DEUM"]; ok {
		t.Error("zone without RH sensor unexpectedly exposes dehumidify demand")
	}
}

func TestZoneWithHumiditySensorKeepsHumiditySetpointAndDemand(t *testing.T) {
	from := map[string]string{
		"Z2_DESCR":      "1",
		"Z2_SENSOR_CHN": "1",
		"Z2_TEMP":       "32769",
		"Z2_RH":         "550",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)

	for _, id := range []string{"Z2_ZONE_SET", "Z2_SET_RH", "Z2_DEUM"} {
		if _, ok := params[id]; !ok {
			t.Errorf("zone with RH sensor is missing %s", id)
		}
	}
}

func TestDisabledParamsClearStaleZoneDiscoveryEntities(t *testing.T) {
	from := map[string]string{
		// Visible temperature-only zone: old DEUM discovery must be removed.
		"Z15_DESCR": "195", "Z15_SENSOR_CHN": "257", "Z15_TEMP": "215", "Z15_RH": "32769",
		// Hidden zone with a stale sensor channel: old LINKED discovery must be removed.
		"Z32_DESCR": "0", "Z32_SENSOR_CHN": "2058", "Z32_TEMP": "269", "Z32_RH": "32769",
		// Visible zone with a humidity probe: do not remove its DEUM entity.
		"Z2_DESCR": "196", "Z2_SENSOR_CHN": "258", "Z2_TEMP": "215", "Z2_RH": "550",
	}

	removals := make(ParamsMap)
	removals.AddDisabledParams(from, false)

	if attr, ok := removals["Z15_DEUM"]; !ok || attr.EntityType != "binary_sensor" {
		t.Errorf("missing binary_sensor tombstone for temperature-only zone 15 DEUM: %+v, exists=%v", attr, ok)
	}
	if attr, ok := removals["Z32_LINKED"]; !ok || attr.EntityType != "sensor" {
		t.Errorf("missing sensor tombstone for hidden zone 32 LINKED: %+v, exists=%v", attr, ok)
	}
	if _, ok := removals["Z2_DEUM"]; ok {
		t.Error("zone 2 has a valid RH probe; its DEUM entity must not be removed")
	}
}

func TestZoneWithHumiditySensorExposesHumiditySetpointReadout(t *testing.T) {
	from := map[string]string{
		"Z3_DESCR":      "1",
		"Z3_SENSOR_CHN": "3",
		"Z3_TEMP":       "215",
		"Z3_RH":         "550",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, false)

	attr, ok := params["Z3_SET_RH"]
	if !ok || attr.EntityType != "number" {
		t.Fatalf("expected writable humidity setpoint number, got %+v (exists=%v)", attr, ok)
	}
	readout, ok := params["Z3_SET_RH_SENSOR"]
	if !ok {
		t.Fatal("humidity setpoint sensor readout is missing")
	}
	if readout.EntityType != "sensor" || readout.StateFrom != "number/Z3_SET_RH" {
		t.Errorf("unexpected humidity setpoint readout mapping: %+v", readout)
	}
}

func TestZoneDEUMIsNamedDehumidificationOnlyMode(t *testing.T) {
	from := map[string]string{
		"Z4_DESCR":      "1",
		"Z4_SENSOR_CHN": "4",
		"Z4_TEMP":       "215",
		"Z4_RH":         "550",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, false)
	if got := params["Z4_DEUM"].Name; got != "Zona 04 dehumidification only mode" {
		t.Errorf("unexpected DEUM name: %q", got)
	}
}


func TestFanOperatingSensorsAreMappedWhenAvailable(t *testing.T) {
	from := map[string]string{
		"D2_SPEED_LOW": "20", "D2_SPEED_ECONOMY": "25",
		"D2_OUTPUT_INTG": "1", "D2_OUTPUT_VALV": "0",
		"D2_MAINOUT": "192", "D2_DPLIMIT": "5",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)
	for _, id := range []string{
		"D2_OUTPUT_RENEW", "D2_OUTPUT_DEUM", "D2_OUTPUT_INTG",
		"D2_OUTPUT_VALV", "D2_BOOST_ACTIVE", "D2_BOOST_REMAINING",
	} {
		if _, ok := params[id]; !ok {
			t.Errorf("fan operating entity %s was not mapped", id)
		}
	}
	if params["D2_BOOST_ACTIVE"].EntityType != "binary_sensor" {
		t.Errorf("Boost active entity type = %q, want binary_sensor", params["D2_BOOST_ACTIVE"].EntityType)
	}
	if params["D2_BOOST_REMAINING"].UnitOfMeasurement != "min" {
		t.Errorf("Boost remaining unit = %q, want min", params["D2_BOOST_REMAINING"].UnitOfMeasurement)
	}
}
